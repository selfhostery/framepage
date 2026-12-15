package catalog_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"framepage/internal/openlibrary"
	"framepage/internal/store"
)

// downOpenLibrary is Open Library not answering.
type downOpenLibrary struct{}

func (downOpenLibrary) Search(context.Context, string, int) ([]openlibrary.Doc, error) {
	return nil, openlibrary.ErrUnavailable
}
func (downOpenLibrary) SearchWork(context.Context, int) (openlibrary.Doc, error) {
	return openlibrary.Doc{}, openlibrary.ErrUnavailable
}
func (downOpenLibrary) Work(context.Context, int) (openlibrary.Work, error) {
	return openlibrary.Work{}, openlibrary.ErrUnavailable
}
func (downOpenLibrary) Author(context.Context, int) (openlibrary.Author, error) {
	return openlibrary.Author{}, openlibrary.ErrUnavailable
}
func (downOpenLibrary) AuthorWorks(context.Context, int, int) ([]openlibrary.Doc, error) {
	return nil, openlibrary.ErrUnavailable
}

// Titles opened while overdue go first even past one whose source is stopped
// for the round: a book opened first, Open Library down, a movie opened after
// it still goes before an older due movie; the book keeps its place.
func TestAnOpenedTitleGoesFirstPastAStoppedSource(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	var asked []int
	e.svc.TMDB = recordingTMDB{TMDB: e.svc.TMDB, mu: &sync.Mutex{}, ids: &asked}
	e.svc.OpenLibrary = downOpenLibrary{}
	oldTitles(t, e, store.TitleTypeMovie, 157336, 129) // 157336 is due earlier
	book, err := e.store.SaveBook(ctx, store.Title{Type: store.TitleTypeBook, OpenLibraryID: 81633, OriginalTitle: "Old",
		Texts: map[string]store.TitleText{"en": {Title: "Old"}}, Book: &store.BookInput{}, RefreshDueAt: e.now.Add(-3 * time.Hour)}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Book(ctx, e.account.ID, book.PublicID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Movie(ctx, e.account.ID, pid(129)); err != nil {
		t.Fatal(err)
	}
	e.svc.RefreshRound(ctx, 0, quietLog())
	if len(asked) != 2 || asked[0] != 129 || asked[1] != 157336 {
		t.Fatalf("order: %v", asked)
	}
	st, _ := e.svc.RefreshStatus(ctx)
	if st.LastRound == nil || st.LastRound.StoppedBy != "openlibrary_unavailable" || st.DueNow != 1 {
		t.Fatalf("status: %+v %+v", st, st.LastRound)
	}
}
