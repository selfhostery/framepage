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

	"framepage/internal/catalog"
	"framepage/internal/openlibrary"
	"framepage/internal/publicid"
	"framepage/internal/store"
)

// The book tools: the same as the movie ones, over Open Library. A book's
// statuses are a series' codes (planning, watching, paused, completed,
// dropped), which mean want to read, reading, paused, read and dropped.

const bookStatusMeaning = "For a book: planning = want to read, watching = reading, paused, completed = read, dropped."

const olDown = "Book data can't be loaded right now (Open Library is not reachable). Books already in the catalog still work."

// isOpenLibraryProblem reports whether err means Open Library can't be used right now.
func isOpenLibraryProblem(err error) bool {
	return errors.Is(err, openlibrary.ErrRateLimited) || errors.Is(err, openlibrary.ErrUnavailable)
}

func unknownBookID(id string) string {
	return fmt.Sprintf("Unknown book id %q. Ids come from search_books or list_my_books; search for the book first.", id)
}

// isBookID reports whether a public id is a book's (an Open Library work's).
func isBookID(id string) bool {
	k, _, ok := publicid.Parse(id)
	return ok && k == publicid.OpenLibraryWork
}

// resolveBook finds the book behind an id, importing it if the catalog doesn't
// have it yet. A problem the model can act on comes back as msg.
func (t *tools) resolveBook(ctx context.Context, id string) (p catalog.BookPage, msg string, err error) {
	p, err = t.svc.Book(ctx, t.account.ID, id)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		return p, unknownBookID(id), nil
	case isOpenLibraryProblem(err):
		slog.Warn("mcp: book import failed", "err", err)
		return p, olDown, nil
	}
	return p, "", err
}

// bookInCatalog finds a book of the catalog by its id, never importing one.
func (t *tools) bookInCatalog(ctx context.Context, id, notThere string) (p catalog.BookPage, msg string, err error) {
	if !isBookID(id) {
		return p, unknownBookID(id), nil
	}
	if _, err := t.svc.LibraryTitleID(ctx, id); errors.Is(err, catalog.ErrNotFound) {
		return p, notThere, nil
	} else if err != nil {
		return p, "", err
	}
	p, err = t.svc.Book(ctx, t.account.ID, id)
	if errors.Is(err, catalog.ErrNotFound) {
		return p, unknownBookID(id), nil
	}
	return p, "", err
}

// ---- search_books ----

type bookSearchItem struct {
	ID       string   `json:"id" jsonschema:"the book's id, for the other tools"`
	Title    string   `json:"title"`
	Authors  []string `json:"authors"`
	Year     *int     `json:"year" jsonschema:"the year it was first published"`
	MyStatus *string  `json:"my_status" jsonschema:"the user's status for it, null if not in their library"`
}

type bookSearchOut struct {
	Results []bookSearchItem `json:"results"`
}

func (t *tools) searchBooks(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, bookSearchOut, error) {
	empty := bookSearchOut{Results: []bookSearchItem{}}
	q := strings.TrimSpace(in.Query)
	if q == "" {
		return fail("The query is empty. Give a book title or an author to search for.", empty)
	}
	limit := in.Limit
	switch {
	case limit == 0:
		limit = defaultSearchLimit
	case limit < 1 || limit > maxSearchLimit:
		return fail(fmt.Sprintf("limit must be from 1 to %d.", maxSearchLimit), empty)
	}
	local, err := t.svc.SearchLocal(ctx, t.account.ID, q, catalog.SearchBooks)
	if err != nil {
		return nil, bookSearchOut{}, internal(err)
	}
	ids := make([]int64, len(local))
	for i, h := range local {
		ids[i] = h.ID
	}
	authors, err := t.svc.BookAuthorNames(ctx, ids, t.lang)
	if err != nil {
		return nil, bookSearchOut{}, internal(err)
	}
	out := empty
	seen := map[string]bool{}
	for _, h := range local {
		seen[h.PublicID] = true
		out.Results = append(out.Results, bookSearchItem{
			ID: h.PublicID, Title: h.Text(t.lang).Title, Authors: nonNil(authors[h.ID]), Year: h.Year, MyStatus: statusPtr(h.Entry),
		})
	}
	note := ""
	hits, err := t.svc.SearchOpenLibrary(ctx, t.account.ID, q)
	switch {
	case isOpenLibraryProblem(err):
		slog.Warn("mcp: open library search failed", "err", err)
		note = " Open Library could not be searched right now, so these are only the books already in the catalog."
	case err != nil:
		return nil, bookSearchOut{}, internal(err)
	default:
		for _, h := range hits {
			if seen[h.PublicID] {
				continue
			}
			seen[h.PublicID] = true
			out.Results = append(out.Results, bookSearchItem{
				ID: h.PublicID, Title: h.Title, Authors: nonNil(h.Authors), Year: h.Year, MyStatus: statusPtr(h.Entry),
			})
		}
	}
	if len(out.Results) > limit {
		out.Results = out.Results[:limit]
	}
	if len(out.Results) == 0 {
		return ok("No books found."+note, out)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Found %d books.%s\n", len(out.Results), note)
	for _, r := range out.Results {
		fmt.Fprintf(&b, "- %s: %s%s%s%s\n", r.ID, r.Title, byText(r.Authors), yearText(r.Year), statusText(r.MyStatus))
	}
	return ok(b.String(), out)
}

func byText(authors []string) string {
	if len(authors) == 0 {
		return ""
	}
	return " by " + strings.Join(authors, ", ")
}

// ---- get_book ----

type bookIDIn struct {
	ID string `json:"id" jsonschema:"the book's id from search_books or list_my_books"`
}

type bookOut struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	OriginalTitle string    `json:"original_title"`
	Year          *int      `json:"year" jsonschema:"the year it was first published"`
	Authors       []string  `json:"authors"`
	Subjects      []string  `json:"subjects" jsonschema:"Open Library's subjects worth showing"`
	Overview      string    `json:"overview" jsonschema:"the description, empty if Open Library has none"`
	PageURL       string    `json:"page_url" jsonschema:"the book's page in the Framepage web app"`
	MyEntry       *entryOut `json:"my_entry" jsonschema:"the user's library entry, null if the book is not in their library"`
}

func (t *tools) getBook(ctx context.Context, _ *mcp.CallToolRequest, in bookIDIn) (*mcp.CallToolResult, bookOut, error) {
	p, msg, err := t.resolveBook(ctx, in.ID)
	if err != nil {
		return nil, bookOut{}, internal(err)
	}
	if msg != "" {
		return fail(msg, bookOut{Authors: []string{}, Subjects: []string{}})
	}
	tx := p.Title.Text(t.lang)
	out := bookOut{
		ID: p.Title.PublicID, Title: tx.Title, OriginalTitle: p.Title.OriginalTitle, Year: p.Title.Year,
		Subjects: nonNil(p.Subjects), Overview: tx.Overview, PageURL: t.baseURL + "/books/" + p.Title.PublicID, Authors: []string{},
	}
	for _, a := range p.AuthorsIn(t.lang) {
		out.Authors = append(out.Authors, a.Name)
	}
	if p.Entry != nil {
		e := entryFrom(*p.Entry)
		out.MyEntry = &e
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s%s%s. ", out.Title, byText(out.Authors), yearText(out.Year))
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

// ---- list_my_books ----

type bookLibraryIn struct {
	Status string `json:"status,omitempty" jsonschema:"all (default), planning, watching, paused, completed or dropped"`
	Sort   string `json:"sort,omitempty" jsonschema:"added (default, newest first), title, year, rating (highest first) or activity (the last change first)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many books, 1 to 100 (default 50)"`
	Offset int    `json:"offset,omitempty" jsonschema:"how many books to skip, for the next page"`
}

type bookLibraryItem struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
	Year    *int     `json:"year"`
	Status  string   `json:"status"`
	Rating  *float64 `json:"rating" jsonschema:"0.5 to 10, null if not rated"`
	AddedAt string   `json:"added_at"`
}

type bookLibraryOut struct {
	Items  []bookLibraryItem `json:"items"`
	Total  int               `json:"total" jsonschema:"how many books match the status filter"`
	Counts map[string]int    `json:"counts" jsonschema:"books per status over the whole library, and under all the sum"`
}

func (t *tools) listMyBooks(ctx context.Context, _ *mcp.CallToolRequest, in bookLibraryIn) (*mcp.CallToolResult, bookLibraryOut, error) {
	empty := bookLibraryOut{Items: []bookLibraryItem{}, Counts: map[string]int{}}
	status := in.Status
	if status == "" {
		status = catalog.StatusAll
	}
	if status != catalog.StatusAll && !slices.Contains(catalog.BookStatuses, status) {
		return fail("status must be all, "+oneOf(catalog.BookStatuses)+".", empty)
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
	res, err := t.svc.Library(ctx, t.account.ID, catalog.LibraryOptions{Type: store.TitleTypeBook, Status: status, Sort: in.Sort, Lang: t.lang})
	if err != nil {
		return nil, bookLibraryOut{}, internal(err)
	}
	out := bookLibraryOut{Items: []bookLibraryItem{}, Total: len(res.Items), Counts: res.Counts}
	if in.Offset < len(res.Items) {
		for _, it := range res.Items[in.Offset:min(len(res.Items), in.Offset+limit)] {
			out.Items = append(out.Items, bookLibraryItem{
				ID: it.Title.PublicID, Title: it.Title.Text(t.lang).Title, Authors: catalog.NamesIn(res.Authors[it.TitleID], t.lang),
				Year: it.Title.Year, Status: it.Status, Rating: fromHalves(it.Rating), AddedAt: it.AddedAt.UTC().Format(time.RFC3339),
			})
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d books match (the library has %d: %d planning, %d watching, %d paused, %d completed, %d dropped). Showing %d from %d.\n",
		out.Total, res.Counts[catalog.StatusAll], res.Counts[store.StatusPlanning], res.Counts[store.StatusWatching], res.Counts[store.StatusPaused],
		res.Counts[store.StatusCompleted], res.Counts[store.StatusDropped], len(out.Items), in.Offset)
	for _, it := range out.Items {
		r := ""
		if it.Rating != nil {
			r = fmt.Sprintf(", rated %g", *it.Rating)
		}
		fmt.Fprintf(&b, "- %s: %s%s%s [%s%s]\n", it.ID, it.Title, byText(it.Authors), yearText(it.Year), it.Status, r)
	}
	return ok(b.String(), out)
}

// ---- update_my_book ----

type updateBookIn struct {
	ID     string         `json:"id" jsonschema:"the book's id"`
	Status string         `json:"status,omitempty" jsonschema:"planning, watching, paused, completed or dropped"`
	Rating OptionalRating `json:"rating,omitempty"`
}

func (t *tools) updateMyBook(ctx context.Context, _ *mcp.CallToolRequest, in updateBookIn) (*mcp.CallToolResult, entryResult, error) {
	patch, msg := patchOf(in.Status, in.Rating, catalog.BookStatuses)
	if msg != "" {
		return fail(msg, entryResult{})
	}
	notThere := notInLibraryOf("book") + " Add it with add_to_library first."
	p, msg, err := t.bookInCatalog(ctx, in.ID, notThere)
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
		return fail("A book on planning (want to read) has no rating. Change its status first, or leave the rating out.", entryResult{})
	case err != nil:
		return nil, entryResult{}, internal(err)
	}
	return ok(updatedText(p.Title.Text(t.lang).Title, e), entryResult{Entry: entryFrom(e)})
}
