package server

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"framepage/internal/openlibrary/openlibraryfake"
)

func toolNames(t *testing.T, s *mcp.ClientSession) []string {
	t.Helper()
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, tool := range res.Tools {
		out = append(out, tool.Name)
	}
	slices.Sort(out)
	return out
}

// The book tools are there only while the library holds books; add and
// remove are there while it holds movies or books.
func TestMCPBookToolsFollowLibraryTypes(t *testing.T) {
	env, _, anna := movieEnv(t)
	rw := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	ro := connectMCP(t, env, newMCPToken(t, anna, "read"))
	if got := toolNames(t, rw); slices.Contains(got, "search_books") {
		t.Fatalf("books off: %v", got)
	}
	setLibraryTypes(t, anna, "movie", "book")
	want := "add_to_library,get_book,get_movie,list_my_books,list_my_movies,remove_from_library,search_books,search_movies,update_my_book,update_my_movie"
	if got := strings.Join(toolNames(t, rw), ","); got != want {
		t.Fatalf("movies and books: %s", got)
	}
	if got := strings.Join(toolNames(t, ro), ","); got != "get_book,get_movie,list_my_books,list_my_movies,search_books,search_movies" {
		t.Fatalf("read-only: %s", got)
	}
	setLibraryTypes(t, anna, "book")
	if got := strings.Join(toolNames(t, rw), ","); got != "add_to_library,get_book,list_my_books,remove_from_library,search_books,update_my_book" {
		t.Fatalf("books only: %s", got)
	}
	res, err := rw.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Name == "add_to_library" && (strings.Contains(tool.Description, "movie") || !strings.Contains(tool.Description, "want to read")) {
			t.Fatalf("add_to_library with books only: %q", tool.Description)
		}
	}
	// A movie id is refused while movies are off.
	mustFail(t, call(t, rw, "add_to_library", map[string]any{"id": pidOf(interstellar)}, nil), "doesn't hold movies")
}

type mcpBookSearch struct {
	Results []struct {
		ID, Title string
		Authors   []string
		Year      *int
		MyStatus  *string `json:"my_status"`
	}
}

func TestMCPBooks(t *testing.T) {
	env, _, anna := movieEnv(t)
	setLibraryTypes(t, anna, "movie", "book")
	s := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	shining := bookPid(openlibraryfake.ShiningID)

	var found mcpBookSearch
	if res := call(t, s, "search_books", map[string]any{"query": "shining"}, &found); res.IsError {
		t.Fatal(resultText(res))
	}
	if len(found.Results) == 0 || found.Results[0].ID != shining || found.Results[0].Title != "The Shining" ||
		len(found.Results[0].Authors) != 1 || found.Results[0].MyStatus != nil {
		t.Fatalf("search: %+v", found)
	}
	mustFail(t, call(t, s, "search_books", map[string]any{"query": " "}, nil), "empty")

	// Opening imports it; then it is in the catalog search too, with its authors.
	var book struct {
		ID, Title string
		Authors   []string
		Subjects  []string
		PageURL   string    `json:"page_url"`
		MyEntry   *mcpEntry `json:"my_entry"`
	}
	if res := call(t, s, "get_book", map[string]any{"id": shining}, &book); res.IsError {
		t.Fatal(resultText(res))
	}
	if book.Title != "The Shining" || len(book.Authors) != 1 || len(book.Subjects) == 0 || book.MyEntry != nil ||
		!strings.HasSuffix(book.PageURL, "/books/"+shining) {
		t.Fatalf("get_book: %+v", book)
	}
	mustFail(t, call(t, s, "get_book", map[string]any{"id": pidOf(interstellar)}, nil), "Unknown book id")
	mustFail(t, call(t, s, "get_movie", map[string]any{"id": shining}, nil), "Unknown movie id")

	// add with a book's own status, update, list, remove.
	mustFail(t, call(t, s, "add_to_library", map[string]any{"id": pidOf(interstellar), "status": "paused"}, nil), "status of a movie")
	if e, added := mcpAdd(t, s, shining, "paused"); !added || e.Status != "paused" {
		t.Fatalf("add: %+v %v", e, added)
	}
	if e, added := mcpAdd(t, s, bookPid(openlibraryfake.SapiensID), ""); !added || e.Status != "planning" {
		t.Fatalf("add Sapiens: %+v %v", e, added)
	}
	mustFail(t, call(t, s, "update_my_book", map[string]any{"id": bookPid(openlibraryfake.SapiensID), "rating": 8}, nil), "want to read")
	var upd mcpEntryResult
	if res := call(t, s, "update_my_book", map[string]any{"id": shining, "status": "completed", "rating": 9.5}, &upd); res.IsError {
		t.Fatal(resultText(res))
	}
	if upd.Entry.Status != "completed" || upd.Entry.Rating == nil || *upd.Entry.Rating != 9.5 {
		t.Fatalf("update: %+v", upd)
	}
	mustFail(t, call(t, s, "update_my_book", map[string]any{"id": shining, "status": "watched"}, nil), "status must be")
	mustFail(t, call(t, s, "update_my_book", map[string]any{"id": bookPid(openlibraryfake.GoodOmensID), "status": "completed"}, nil), "not in the user's library")
	mustFail(t, call(t, s, "update_my_movie", map[string]any{"id": shining, "status": "completed"}, nil), "")

	var list struct {
		Items []struct {
			ID, Status string
			Authors    []string
		}
		Total  int
		Counts map[string]int
	}
	if res := call(t, s, "list_my_books", map[string]any{"sort": "title"}, &list); res.IsError {
		t.Fatal(resultText(res))
	}
	if list.Total != 2 || list.Counts["all"] != 2 || list.Counts["completed"] != 1 || list.Counts["paused"] != 0 ||
		list.Items[0].ID != bookPid(openlibraryfake.SapiensID) || len(list.Items[1].Authors) != 1 {
		t.Fatalf("list: %+v", list)
	}
	if res := call(t, s, "list_my_books", map[string]any{"status": "paused"}, &list); res.IsError || list.Total != 0 {
		t.Fatalf("list paused: %+v %s", list, resultText(res))
	}
	// Movies stay apart.
	var movies struct{ Total int }
	if call(t, s, "list_my_movies", nil, &movies); movies.Total != 0 {
		t.Fatalf("movies: %+v", movies)
	}

	var removed mcpEntryResult
	if res := call(t, s, "remove_from_library", map[string]any{"id": shining}, &removed); res.IsError || removed.Entry.Status != "completed" {
		t.Fatalf("remove: %+v %s", removed, resultText(res))
	}
	mustFail(t, call(t, s, "remove_from_library", map[string]any{"id": shining}, nil), "This book is not in the user's library")

	// Search now marks Sapiens as in the library, from the catalog.
	if call(t, s, "search_books", map[string]any{"query": "sapiens"}, &found); len(found.Results) == 0 ||
		found.Results[0].MyStatus == nil || *found.Results[0].MyStatus != "planning" || len(found.Results[0].Authors) != 1 {
		t.Fatalf("search again: %+v", found)
	}
}

// Open Library down: the catalog still answers, the rest says why.
func TestMCPBooksWhenOpenLibraryFails(t *testing.T) {
	env, _, anna := movieEnv(t)
	setLibraryTypes(t, anna, "book")
	s := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	mcpAdd(t, s, bookPid(openlibraryfake.ShiningID), "")
	olDown(env, http.StatusServiceUnavailable)
	var found mcpBookSearch
	res := call(t, s, "search_books", map[string]any{"query": "shining"}, &found)
	if res.IsError || len(found.Results) != 1 || !strings.Contains(resultText(res), "Open Library could not be searched") {
		t.Fatalf("search: %+v %s", found, resultText(res))
	}
	mustFail(t, call(t, s, "get_book", map[string]any{"id": bookPid(openlibraryfake.SapiensID)}, nil), "Open Library is not reachable")
	if res := call(t, s, "get_book", map[string]any{"id": bookPid(openlibraryfake.ShiningID)}, nil); res.IsError {
		t.Fatalf("a book in the catalog: %s", resultText(res))
	}
}
