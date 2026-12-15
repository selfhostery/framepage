package mcptools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"framepage/internal/anilist"
	"framepage/internal/catalog"
	"framepage/internal/publicid"
	"framepage/internal/store"
)

// The manga tools: the same as the book ones, over AniList. A manga's
// statuses are a series' codes (planning, watching, paused, completed,
// dropped), which mean plan to read, reading, paused, read and dropped.

const mangaStatusMeaning = "For a manga: planning = plan to read, watching = reading, paused, completed = read, dropped."

const alDown = "Manga data can't be loaded right now (AniList is not reachable). Manga already in the catalog still work."

// isAniListProblem reports whether err means AniList can't be used right now.
func isAniListProblem(err error) bool {
	return errors.Is(err, anilist.ErrRateLimited) || errors.Is(err, anilist.ErrUnavailable)
}

func unknownMangaID(id string) string {
	return fmt.Sprintf("Unknown manga id %q. Ids come from search_manga or list_my_manga; search for the manga first.", id)
}

// isMangaID reports whether a public id is a manga's (an AniList manga's).
func isMangaID(id string) bool {
	k, _, ok := publicid.Parse(id)
	return ok && k == publicid.AniListManga
}

// resolveManga finds the manga behind an id, importing it if the catalog
// doesn't have it yet. A problem the model can act on comes back as msg.
func (t *tools) resolveManga(ctx context.Context, id string) (p catalog.MangaPage, msg string, err error) {
	p, err = t.svc.Manga(ctx, t.account.ID, id)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		return p, unknownMangaID(id), nil
	case isAniListProblem(err):
		slog.Warn("mcp: manga import failed", "err", err)
		return p, alDown, nil
	}
	return p, "", err
}

// mangaInCatalog finds a manga of the catalog by its id, never importing one.
func (t *tools) mangaInCatalog(ctx context.Context, id, notThere string) (p catalog.MangaPage, msg string, err error) {
	if !isMangaID(id) {
		return p, unknownMangaID(id), nil
	}
	if _, err := t.svc.LibraryTitleID(ctx, id); errors.Is(err, catalog.ErrNotFound) {
		return p, notThere, nil
	} else if err != nil {
		return p, "", err
	}
	p, err = t.svc.Manga(ctx, t.account.ID, id)
	if errors.Is(err, catalog.ErrNotFound) {
		return p, unknownMangaID(id), nil
	}
	return p, "", err
}

func (t *tools) addMangaTools(s *mcp.Server, canWrite bool) {
	f, tr := false, true
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_manga",
		Description: "Search for manga (also manhwa, manhua and the like) by title: English, romaji or the original. Use it to find a manga's id before get_manga or add_to_library. Results include whether each manga is already in the user's library.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &tr},
	}, t.searchManga)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_manga",
		Description: "Get everything about one manga by its id (from search_manga or list_my_manga): its names, author and artist, years, chapters and volumes, whether it is still coming out, genres, tags, description, a link to its page, and the user's own status and rating if it is in their library. Opening a manga that is new to this server adds it to the shared catalog; it needs only read access.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: &f, OpenWorldHint: &tr},
	}, t.getManga)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_my_manga",
		Description: "List the manga in the user's own library, filtered by status and sorted. Also returns how many manga the library has in each status, so counting needs no paging. " + mangaStatusMeaning,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &f},
	}, t.listMyManga)
	if !canWrite {
		return
	}
	mcp.AddTool(s, &mcp.Tool{
		Name: "update_my_manga",
		Description: "Change the status and/or the rating of a manga that is in the user's library; give at least one. " + mangaStatusMeaning + " " +
			"A manga with status planning has no rating: rating it is refused, and moving a rated manga to planning removes its rating, " +
			"so confirm that with the user before doing it.",
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &f}, // destructive by default
		InputSchema: ratingSchema[updateMangaIn]("manga"),
	}, t.updateMyManga)
}

// ---- search_manga ----

type mangaSearchItem struct {
	ID       string   `json:"id" jsonschema:"the manga's id, for the other tools"`
	Title    string   `json:"title"`
	Creators []string `json:"creators" jsonschema:"its author and artist"`
	Year     *int     `json:"year" jsonschema:"the year it started"`
	MyStatus *string  `json:"my_status" jsonschema:"the user's status for it, null if not in their library"`
}

type mangaSearchOut struct {
	Results []mangaSearchItem `json:"results"`
}

func (t *tools) searchManga(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, mangaSearchOut, error) {
	empty := mangaSearchOut{Results: []mangaSearchItem{}}
	q := strings.TrimSpace(in.Query)
	if q == "" {
		return fail("The query is empty. Give a manga title to search for.", empty)
	}
	limit := in.Limit
	switch {
	case limit == 0:
		limit = defaultSearchLimit
	case limit < 1 || limit > maxSearchLimit:
		return fail(fmt.Sprintf("limit must be from 1 to %d.", maxSearchLimit), empty)
	}
	res, err := t.svc.SearchManga(ctx, t.account.ID, q, t.lang)
	if err != nil {
		return nil, mangaSearchOut{}, internal(err)
	}
	note := ""
	if res.AniList != catalog.SourceOK {
		note = " AniList could not be searched right now, so these are only the manga already in the catalog."
	}
	out := empty
	for _, h := range res.Manga {
		out.Results = append(out.Results, mangaSearchItem{ID: h.PublicID, Title: h.Title, Creators: nonNil(h.Authors), Year: h.Year,
			MyStatus: statusPtr(h.Entry)})
	}
	if len(out.Results) > limit {
		out.Results = out.Results[:limit]
	}
	if len(out.Results) == 0 {
		return ok("No manga found."+note, out)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Found %d manga.%s\n", len(out.Results), note)
	for _, r := range out.Results {
		fmt.Fprintf(&b, "- %s: %s%s%s%s\n", r.ID, r.Title, byText(r.Creators), yearText(r.Year), statusText(r.MyStatus))
	}
	return ok(b.String(), out)
}

// ---- get_manga ----

type mangaIDIn struct {
	ID string `json:"id" jsonschema:"the manga's id from search_manga or list_my_manga"`
}

type mangaCreatorOut struct {
	Name string `json:"name"`
	Job  string `json:"job" jsonschema:"Story, Art or Story & Art"`
}

type mangaOut struct {
	ID          string            `json:"id"`
	Title       string            `json:"title" jsonschema:"the English name, else the romaji"`
	Romaji      string            `json:"title_romaji"`
	Native      string            `json:"title_native" jsonschema:"the original name, empty if AniList has none"`
	Creators    []mangaCreatorOut `json:"creators"`
	Format      string            `json:"format" jsonschema:"manga or one_shot"`
	Publication string            `json:"publication" jsonschema:"finished, releasing, not_yet_released, cancelled, hiatus, or empty when unknown"`
	StartYear   *int              `json:"start_year"`
	EndYear     *int              `json:"end_year"`
	Chapters    *int              `json:"chapters" jsonschema:"null while it is coming out or when unknown"`
	Volumes     *int              `json:"volumes"`
	Categories  []string          `json:"categories" jsonschema:"manga, manhwa, manhua, manfra or oel_manga"`
	Genres      []string          `json:"genres"`
	Tags        []string          `json:"tags"`
	Overview    string            `json:"overview" jsonschema:"the description, empty if AniList has none"`
	PageURL     string            `json:"page_url" jsonschema:"the manga's page in the Framepage web app"`
	MyEntry     *entryOut         `json:"my_entry" jsonschema:"the user's library entry, null if the manga is not in their library"`
}

func (t *tools) getManga(ctx context.Context, _ *mcp.CallToolRequest, in mangaIDIn) (*mcp.CallToolResult, mangaOut, error) {
	empty := mangaOut{Creators: []mangaCreatorOut{}, Categories: []string{}, Genres: []string{}, Tags: []string{}}
	p, msg, err := t.resolveManga(ctx, in.ID)
	if err != nil {
		return nil, mangaOut{}, internal(err)
	}
	if msg != "" {
		return fail(msg, empty)
	}
	tx := p.Title.Text(t.lang)
	m := p.Info
	out := mangaOut{
		ID: p.Title.PublicID, Title: tx.Title, Romaji: m.Romaji, Native: m.Native, Creators: []mangaCreatorOut{},
		Format: m.Format, Publication: m.Publication, StartYear: p.Title.Year, EndYear: m.EndYear, Chapters: m.Chapters, Volumes: m.Volumes,
		Categories: nonNil(p.Title.Categories), Genres: nonNil(m.Genres), Tags: nonNil(m.Tags), Overview: tx.Overview,
		PageURL: t.baseURL + "/manga/" + p.Title.PublicID,
	}
	names := []string{}
	for i, c := range p.CreatorsIn(t.lang) {
		out.Creators = append(out.Creators, mangaCreatorOut{Name: c.Name, Job: p.Creators[i].Job})
		names = append(names, c.Name)
	}
	if p.Entry != nil {
		e := entryFrom(*p.Entry)
		out.MyEntry = &e
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s%s%s", out.Title, byText(names), yearText(out.StartYear))
	if out.Chapters != nil {
		fmt.Fprintf(&b, ", %d chapters", *out.Chapters)
	}
	if out.Publication != "" {
		b.WriteString(", " + strings.ReplaceAll(out.Publication, "_", " "))
	}
	b.WriteString(". ")
	if out.MyEntry == nil {
		b.WriteString("Not in the user's library.")
	} else {
		b.WriteString("In the user's library: " + out.MyEntry.Status)
		if out.MyEntry.Rating != nil {
			fmt.Fprintf(&b, ", rated %g", *out.MyEntry.Rating)
		}
		b.WriteString(".")
	}
	b.WriteString(" " + out.PageURL)
	return ok(b.String(), out)
}

// ---- list_my_manga ----

type mangaLibraryIn struct {
	Status string `json:"status,omitempty" jsonschema:"all (default), planning, watching, paused, completed or dropped"`
	Sort   string `json:"sort,omitempty" jsonschema:"added (default, newest first), title, year, rating (highest first) or activity (the last change first)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many manga, 1 to 100 (default 50)"`
	Offset int    `json:"offset,omitempty" jsonschema:"how many manga to skip, for the next page"`
}

type mangaLibraryItem struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Creators []string `json:"creators"`
	Year     *int     `json:"year"`
	Status   string   `json:"status"`
	Rating   *float64 `json:"rating" jsonschema:"0.5 to 10, null if not rated"`
	AddedAt  string   `json:"added_at"`
}

type mangaLibraryOut struct {
	Items  []mangaLibraryItem `json:"items"`
	Total  int                `json:"total" jsonschema:"how many manga match the status filter"`
	Counts map[string]int     `json:"counts" jsonschema:"manga per status over the whole library, and under all the sum"`
}

func (t *tools) listMyManga(ctx context.Context, _ *mcp.CallToolRequest, in mangaLibraryIn) (*mcp.CallToolResult, mangaLibraryOut, error) {
	empty := mangaLibraryOut{Items: []mangaLibraryItem{}, Counts: map[string]int{}}
	status := in.Status
	if status == "" {
		status = catalog.StatusAll
	}
	if status != catalog.StatusAll && !slices.Contains(catalog.MangaStatuses, status) {
		return fail("status must be all, "+oneOf(catalog.MangaStatuses)+".", empty)
	}
	if in.Sort != "" && !slices.Contains(catalog.Sorts, in.Sort) {
		return fail("sort must be "+oneOf(catalog.Sorts)+".", empty)
	}
	limit := in.Limit
	switch {
	case limit == 0:
		limit = defaultListLimit
	case limit < 1 || limit > maxListLimit:
		return fail(fmt.Sprintf("limit must be from 1 to %d.", maxListLimit), empty)
	}
	if in.Offset < 0 {
		return fail("offset can't be negative.", empty)
	}
	res, err := t.svc.Library(ctx, t.account.ID, catalog.LibraryOptions{Type: store.TitleTypeManga, Status: status, Sort: in.Sort, Lang: t.lang})
	if err != nil {
		return nil, mangaLibraryOut{}, internal(err)
	}
	out := mangaLibraryOut{Items: []mangaLibraryItem{}, Total: len(res.Items), Counts: res.Counts}
	if in.Offset < len(res.Items) {
		for _, it := range res.Items[in.Offset:min(len(res.Items), in.Offset+limit)] {
			out.Items = append(out.Items, mangaLibraryItem{
				ID: it.Title.PublicID, Title: it.Title.Text(t.lang).Title, Creators: catalog.NamesIn(res.Authors[it.TitleID], t.lang),
				Year: it.Title.Year, Status: it.Status, Rating: fromHalves(it.Rating), AddedAt: it.AddedAt.UTC().Format(time.RFC3339),
			})
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d manga match (the library has %d: %d planning, %d watching, %d paused, %d completed, %d dropped). Showing %d from %d.\n",
		out.Total, res.Counts[catalog.StatusAll], res.Counts[store.StatusPlanning], res.Counts[store.StatusWatching], res.Counts[store.StatusPaused],
		res.Counts[store.StatusCompleted], res.Counts[store.StatusDropped], len(out.Items), in.Offset)
	for _, it := range out.Items {
		r := ""
		if it.Rating != nil {
			r = fmt.Sprintf(", rated %g", *it.Rating)
		}
		fmt.Fprintf(&b, "- %s: %s%s%s [%s%s]\n", it.ID, it.Title, byText(it.Creators), yearText(it.Year), it.Status, r)
	}
	return ok(b.String(), out)
}

// ---- update_my_manga ----

type updateMangaIn struct {
	ID     string         `json:"id" jsonschema:"the manga's id"`
	Status string         `json:"status,omitempty" jsonschema:"planning, watching, paused, completed or dropped"`
	Rating OptionalRating `json:"rating,omitempty"`
}

func (t *tools) updateMyManga(ctx context.Context, _ *mcp.CallToolRequest, in updateMangaIn) (*mcp.CallToolResult, entryResult, error) {
	patch, msg := patchOf(in.Status, in.Rating, catalog.MangaStatuses)
	if msg != "" {
		return fail(msg, entryResult{})
	}
	notThere := notInLibraryOf("manga") + " Add it with add_to_library first."
	p, msg, err := t.mangaInCatalog(ctx, in.ID, notThere)
	if err != nil {
		return nil, entryResult{}, internal(err)
	}
	if msg != "" {
		return fail(msg, entryResult{})
	}
	e, err := t.svc.UpdateLibraryEntry(ctx, t.account.ID, p.Title.ID, patch)
	switch {
	case errors.Is(err, catalog.ErrNotInLibrary):
		return fail(notThere, entryResult{})
	case errors.Is(err, catalog.ErrRatingNotAllowed):
		return fail("A manga on planning (plan to read) has no rating. Change its status first, or leave the rating out.", entryResult{})
	case err != nil:
		return nil, entryResult{}, internal(err)
	}
	return ok(updatedText(p.Title.Text(t.lang).Title, e), entryResult{Entry: entryFrom(e)})
}
