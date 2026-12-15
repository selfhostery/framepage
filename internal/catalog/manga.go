package catalog

import (
	"context"
	"errors"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"framepage/internal/anilist"
	"framepage/internal/images"
	"framepage/internal/publicid"
	"framepage/internal/store"
)

// AniList is what the service needs from AniList (*anilist.Client).
type AniList interface {
	Manga(ctx context.Context, id int) (anilist.Media, error)
	Staff(ctx context.Context, id int) (anilist.Staff, error)
	Search(ctx context.Context, query string, limit int) (anilist.SearchResult, error)
}

// MangaStatuses are the statuses a manga can have in a library: the same
// codes as a series' and a book's, which clients name for reading (planning
// is "Plan to read", watching "Reading", completed "Read").
var MangaStatuses = SeriesStatuses

// How much of AniList a manga shows.
const maxTagsShown = 10

// MangaPage is what a manga's page shows.
type MangaPage struct {
	Title    store.Title
	Entry    *store.LibraryEntry // the user's library entry, nil if not in their library
	Info     store.MangaInfo
	Creators []store.CreditRow // its makers (Story, Art, Story & Art) in AniList's order
}

// Manga returns a manga by its public id, for its page. A manga the catalog
// lacks is imported from AniList first, the only time this waits on
// AniList. A malformed id, or one of another kind, is ErrNotFound.
func (s *Service) Manga(ctx context.Context, accountID int64, publicID string) (MangaPage, error) {
	t, err := s.mangaOrImport(ctx, publicID)
	if err != nil {
		return MangaPage{}, err
	}
	p := MangaPage{Title: t}
	if p.Info, err = s.Store.MangaInfoOf(ctx, t.ID); err != nil {
		return MangaPage{}, err
	}
	credits, err := s.Store.CreditsOf(ctx, t.ID)
	if err != nil {
		return MangaPage{}, err
	}
	for _, c := range credits {
		if slices.Contains(store.MangaJobs, c.Job) {
			p.Creators = append(p.Creators, c)
		}
	}
	e, err := s.Store.LibraryEntryFor(ctx, accountID, t.ID)
	switch {
	case err == nil:
		p.Entry = &e
	case !errors.Is(err, store.ErrNotFound):
		return MangaPage{}, err
	}
	return p, nil
}

// CreatorsIn are the manga's makers as its page shows them, names in lang.
func (p MangaPage) CreatorsIn(lang string) []Person {
	out := make([]Person, 0, len(p.Creators))
	for _, c := range p.Creators {
		out = append(out, personOf(c, lang))
	}
	return out
}

// mangaOrImport loads a manga from the catalog by its public id, or imports
// it from AniList when the id is an AniList manga's.
func (s *Service) mangaOrImport(ctx context.Context, publicID string) (store.Title, error) {
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if err == nil && t.Type != store.TitleTypeManga {
		return store.Title{}, ErrNotFound
	}
	if err == nil {
		s.refreshSoon(t)
	}
	if !errors.Is(err, store.ErrNotFound) {
		return t, err
	}
	k, alID, ok := publicid.Parse(publicID)
	if !ok || k != publicid.AniListManga {
		return store.Title{}, ErrNotFound
	}
	// The shared import must not fail because the first caller went away.
	ctx = context.WithoutCancel(ctx)
	v, err, _ := s.imports.Do("al/"+strconv.Itoa(alID), func() (any, error) {
		// A caller that missed the manga just before another import saved it.
		if t, err := s.Store.TitleByAniList(ctx, alID); !errors.Is(err, store.ErrNotFound) {
			return t, err
		}
		return s.importManga(ctx, alID)
	})
	if err != nil {
		return store.Title{}, err
	}
	return v.(store.Title), nil
}

// importManga fetches a manga from AniList (one request: the manga with its
// makers) and saves it. It is also the refresh of a manga in the catalog.
func (s *Service) importManga(ctx context.Context, alID int) (store.Title, error) {
	t, err := s.fetchManga(ctx, alID)
	if err != nil {
		return store.Title{}, err
	}
	return s.Store.SaveManga(ctx, t, s.Now())
}

// fetchManga reads a manga from AniList as the catalog stores it.
// ErrNotFound when AniList has none, or it is not a manga (a light novel is
// a book).
func (s *Service) fetchManga(ctx context.Context, alID int) (store.Title, error) {
	if s.AniList == nil {
		return store.Title{}, anilist.ErrUnavailable
	}
	m, err := s.AniList.Manga(ctx, alID)
	if errors.Is(err, anilist.ErrNotFound) {
		return store.Title{}, ErrNotFound
	}
	if err != nil {
		return store.Title{}, err
	}
	cover := images.AniListCoverPath(m.Cover.ExtraLarge)
	info := store.MangaInfo{
		Format: strings.ToLower(m.Format), Publication: strings.ToLower(m.Status),
		Chapters: positive(m.Chapters), Volumes: positive(m.Volumes),
		Romaji: strings.TrimSpace(m.Title.Romaji), English: strings.TrimSpace(m.Title.English), Native: strings.TrimSpace(m.Title.Native),
		EndYear: validYear(m.EndDate.Year), Genres: m.Genres, Tags: shownTags(m.Tags), Popularity: m.Popularity,
	}
	original := cmpOr(info.Native, info.Romaji, info.English)
	if original == "" {
		return store.Title{}, ErrNotFound // a manga without a name is no manga to show
	}
	var countries []string
	if m.Country != "" {
		countries = []string{strings.ToUpper(m.Country)}
	}
	now := s.Now()
	year := validYear(m.StartDate.Year)
	t := store.Title{
		Type: store.TitleTypeManga, AniListID: m.ID, OriginalTitle: original, ReleaseDate: m.StartDate.String(), Year: year,
		PosterPath: cover, Countries: countries,
		Texts: map[string]store.TitleText{
			"en": {Title: MangaTitle(info), Overview: CleanAniListText(m.Description), PosterPath: cover},
		},
		Manga:        &store.MangaInput{MangaInfo: info, Creators: creatorsOf(m.Staff.Edges)},
		RefreshDueAt: now.Add(MangaRefreshInterval(info.Publication)),
	}
	return t, nil
}

// MangaTitle is the name a manga is shown by: its English name, else the
// romaji (AniList's name of it in Latin letters), else the original.
func MangaTitle(m store.MangaInfo) string {
	return cmpOr(m.English, m.Romaji, m.Native)
}

func cmpOr(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func positive(v *int) *int {
	if v == nil || *v <= 0 {
		return nil
	}
	return v
}

// shownTags are the names of the tags worth showing: no spoilers, the best
// fitting first (AniList's rank), at most ten.
func shownTags(tags []anilist.Tag) []string {
	ok := slices.DeleteFunc(slices.Clone(tags), func(t anilist.Tag) bool {
		return t.IsGeneralSpoiler || t.IsMediaSpoiler || strings.TrimSpace(t.Name) == ""
	})
	slices.SortStableFunc(ok, func(a, b anilist.Tag) int { return b.Rank - a.Rank })
	out := []string{}
	for _, t := range ok {
		if len(out) == maxTagsShown {
			break
		}
		out = append(out, strings.TrimSpace(t.Name))
	}
	return out
}

// MangaJob is the job of a person on a manga by their role on AniList:
// Story & Art, Story (also "Original Story", "Original Creator") or Art; ""
// for anyone else (assistants, translators, letterers, …), who is no maker.
// What AniList adds in brackets ("Story (ch. 1-50)") doesn't change it.
func MangaJob(role string) string {
	r := strings.ToLower(strings.TrimSpace(role))
	if i := strings.IndexByte(r, '('); i >= 0 {
		r = strings.TrimSpace(r[:i])
	}
	switch r {
	case "story & art", "story and art":
		return store.MangaJobStoryArt
	case "story", "original story", "original creator":
		return store.MangaJobStory
	case "art":
		return store.MangaJobArt
	}
	return ""
}

// creatorsOf are a manga's makers in AniList's order: one credit a person,
// Story & Art for someone with both.
func creatorsOf(edges []anilist.StaffRole) []store.CreatorInput {
	var out []store.CreatorInput
	at := map[int]int{}
	for _, e := range edges {
		job := MangaJob(e.Role)
		if job == "" || e.Staff.ID <= 0 {
			continue
		}
		if i, ok := at[e.Staff.ID]; ok {
			if out[i].Job != job {
				out[i].Job = store.MangaJobStoryArt
			}
			continue
		}
		at[e.Staff.ID] = len(out)
		out = append(out, store.CreatorInput{AniListID: e.Staff.ID, Name: strings.TrimSpace(cmpOr(e.Staff.Name.Full, e.Staff.Name.Native)),
			PhotoPath: images.AniListStaffPath(e.Staff.Image.Large), Job: job})
	}
	return out
}

// MangaRefreshInterval is how long a manga stays as it is before the
// catalog refresh fetches it again: one still coming out (or on a break, or
// not out yet) gets chapters and volumes, so in a week; any other in a month.
func MangaRefreshInterval(publication string) time.Duration {
	switch publication {
	case "releasing", "hiatus", "not_yet_released":
		return 7 * 24 * time.Hour
	}
	return 30 * 24 * time.Hour
}

var (
	breakTag   = regexp.MustCompile(`(?i)<br\s*/?>`)
	anyTag     = regexp.MustCompile(`<[^>]*>`)
	spoiler    = regexp.MustCompile(`(?s)~!.*?!~`)
	manyBreaks = regexp.MustCompile(`\n{3,}`)
)

// CleanAniListText is AniList's description (of a manga or a person) as
// plain text: its line breaks kept, its HTML tags and spoilers (~!…!~)
// dropped, its entities read.
func CleanAniListText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = breakTag.ReplaceAllString(s, "\n")
	s = spoiler.ReplaceAllString(s, "")
	s = anyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	s = manyBreaks.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
	return strings.TrimSpace(s)
}

// importStaff fetches a person from AniList with their manga and stores
// them (their page's first open).
func (s *Service) importStaff(ctx context.Context, alID int) error {
	if s.AniList == nil {
		return anilist.ErrUnavailable
	}
	st, err := s.AniList.Staff(ctx, alID)
	if errors.Is(err, anilist.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	d := store.StaffDetails{
		CreatorInput: store.CreatorInput{AniListID: st.ID, Name: strings.TrimSpace(cmpOr(st.Name.Full, st.Name.Native)),
			PhotoPath: images.AniListStaffPath(st.Image.Large)},
		Bio: CleanAniListText(st.Description), Birthday: st.DateOfBirth.String(), Deathday: st.DateOfDeath.String(),
		Manga: []store.PersonManga{},
	}
	at := map[int]int{}
	for _, e := range st.Manga.Edges {
		role := MangaJob(e.Role)
		if role == "" {
			role = strings.TrimSpace(e.Role)
		}
		if i, ok := at[e.Media.ID]; ok {
			// Two roles on one manga: Story and Art make Story & Art.
			if j := MangaJob(d.Manga[i].Role); j != "" && MangaJob(role) != "" && j != MangaJob(role) {
				d.Manga[i].Role = store.MangaJobStoryArt
			}
			continue
		}
		at[e.Media.ID] = len(d.Manga)
		d.Manga = append(d.Manga, store.PersonManga{AniListID: e.Media.ID,
			Title:         cmpOr(strings.TrimSpace(e.Media.Title.English), strings.TrimSpace(e.Media.Title.Romaji), strings.TrimSpace(e.Media.Title.Native)),
			OriginalTitle: cmpOr(strings.TrimSpace(e.Media.Title.Native), strings.TrimSpace(e.Media.Title.Romaji), strings.TrimSpace(e.Media.Title.English)),
			Year:          validYear(e.Media.StartDate.Year), CoverPath: images.AniListCoverPath(e.Media.Cover.ExtraLarge), Role: role})
	}
	_, err = s.Store.SaveStaff(ctx, d, s.Now())
	return err
}

// MangaItem is a manga on a person's page: from their manga on AniList and
// the catalog's manga they made. It may not be in the catalog: its public id
// encodes the AniList id, so opening it imports it.
type MangaItem struct {
	PublicID      string
	Title         string
	OriginalTitle string // the original (native) title, else the romaji; Title when not known
	Year          *int
	CoverPath     string
	Role          string              // "Story & Art", "Story", "Art", or AniList's role of another job
	Entry         *store.LibraryEntry // the user's library entry, nil if not in their library
}

// personManga lists a person's manga: the snapshot of AniList's list and the
// catalog's manga they made, newest first (no year last).
func (s *Service) personManga(ctx context.Context, accountID int64, p store.Person) ([]MangaItem, error) {
	catalogManga, err := s.Store.PersonCatalogManga(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	all := append(slices.Clone(p.Manga), catalogManga...)
	ids := make([]int, 0, len(all))
	seen := map[int]bool{}
	var list []store.PersonManga
	for _, m := range all {
		if seen[m.AniListID] {
			continue
		}
		seen[m.AniListID] = true
		ids = append(ids, m.AniListID)
		list = append(list, m)
	}
	known, err := s.Store.LookupAniList(ctx, accountID, ids)
	if err != nil {
		return nil, err
	}
	out := []MangaItem{}
	for _, m := range list {
		pid, ok := publicid.For(publicid.AniListManga, m.AniListID)
		if !ok {
			continue
		}
		out = append(out, MangaItem{PublicID: pid, Title: m.Title, OriginalTitle: cmpOr(m.OriginalTitle, m.Title), Year: m.Year, CoverPath: m.CoverPath, Role: m.Role,
			Entry: known[m.AniListID].Entry})
	}
	slices.SortStableFunc(out, func(a, b MangaItem) int { return nilLast(a.Year, b.Year) })
	return out, nil
}

// MangaCreatorNames are the makers' names of manga in the catalog (by title
// id) in lang, in AniList's order: for lists that show manga without their
// pages, like search results.
func (s *Service) MangaCreatorNames(ctx context.Context, titleIDs []int64, lang string) (map[int64][]string, error) {
	all, err := s.Store.MangaCreators(ctx, titleIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]string, len(all))
	for id, names := range all {
		out[id] = NamesIn(names, lang)
	}
	return out, nil
}
