package server

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
	"framepage/internal/tmdb/tmdbfake"
)

// The library sync and matching (docs/media-servers.md, "Background jobs"
// and "Sync rules"), on the fake Plex and the fake TMDB. Tests run the sync
// themselves with SyncDue, as the background loop would.

type mediaAnswer struct {
	Accounts []struct {
		ID       int64   `json:"id"`
		SyncedAt *string `json:"syncedAt"`
		Servers  []struct {
			Name      string  `json:"name"`
			Error     *string `json:"error"`
			SyncedAt  *string `json:"syncedAt"`
			Libraries []struct {
				Title    string  `json:"title"`
				Items    int     `json:"items"`
				SyncedAt *string `json:"syncedAt"`
			} `json:"libraries"`
		} `json:"servers"`
	} `json:"accounts"`
	Syncing   bool `json:"syncing"`
	Unmatched int  `json:"unmatched"`
}

func mediaStatus(t *testing.T, c *client) mediaAnswer {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/media", nil)
	expectStatus(t, resp, http.StatusOK)
	var a mediaAnswer
	if err := json.Unmarshal(readMediaBody(t, resp), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

type unmatchedItem struct {
	Server, Library string
	Title           string
	Year            *int
	File            *string
	Reason          string
	Candidates      []importCandidateBody
}

type unmatchedAnswer struct{ Items []unmatchedItem }

// unmatched is what isn't matched in c's libraries, as the import pages of
// its accounts list it (an account whose import isn't ready lists nothing),
// by library.
func unmatched(t *testing.T, c *client) unmatchedAnswer {
	t.Helper()
	var a unmatchedAnswer
	for _, acc := range myMedia(t, c) {
		path := "/api/me/media/server-accounts/" + strconv.FormatInt(acc.ID, 10) + "/import"
		resp := c.do(t, http.MethodGet, path, nil)
		if resp.StatusCode == http.StatusConflict {
			readMediaBody(t, resp)
			continue
		}
		expectStatus(t, resp, http.StatusOK)
		var p importPageBody
		if err := json.Unmarshal(readMediaBody(t, resp), &p); err != nil {
			t.Fatal(err)
		}
		if p.Unmatched == 0 {
			continue
		}
		resp = c.do(t, http.MethodGet, path+"?filter=unmatched", nil)
		expectStatus(t, resp, http.StatusOK)
		var page importPageBody
		if err := json.Unmarshal(readMediaBody(t, resp), &page); err != nil {
			t.Fatal(err)
		}
		for _, r := range page.Items {
			it := unmatchedItem{Server: r.Library.Server.Name, Library: r.Library.Title, Title: r.Title, Year: r.Year, File: r.File, Candidates: r.Candidates}
			if r.Reason != nil {
				it.Reason = *r.Reason
			}
			a.Items = append(a.Items, it)
		}
	}
	// By library, then by title as the page lists them.
	slices.SortStableFunc(a.Items, func(x, y unmatchedItem) int {
		return cmp.Or(strings.Compare(x.Server, y.Server), strings.Compare(x.Library, y.Library))
	})
	return a
}

// pending is how many movies and series still wait to be matched.
func (e *testEnv) pending(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM media_server_items WHERE match IS NULL AND type <> 'episode'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// describe lists the unmatched items as "Title (year) reason: candidates".
func (a unmatchedAnswer) describe() string {
	var out []string
	for _, it := range a.Items {
		s := it.Library + "/" + it.Title
		if it.Year != nil {
			s += " (" + strconv.Itoa(*it.Year) + ")"
		}
		s += " " + it.Reason
		var cs []string
		for _, c := range it.Candidates {
			y := "?"
			if c.Year != nil {
				y = strconv.Itoa(*c.Year)
			}
			cs = append(cs, c.Title+" "+y)
		}
		if len(cs) > 0 {
			s += ": " + strings.Join(cs, ", ")
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

// sync runs one round of the background sync, as if an hour had passed.
func (e *testEnv) sync(t *testing.T) {
	t.Helper()
	e.advance(2 * time.Hour)
	e.media.SyncDue(context.Background(), slog.New(slog.DiscardHandler), time.Hour)
}

// homeItems is what the database has of the owner's server: "key type
// match tmdb", sorted.
func (e *testEnv) homeItems(t *testing.T) []string {
	t.Helper()
	rows, err := e.db.Query(`SELECT i.external_key, i.type, COALESCE(i.match, '-'), COALESCE(i.tmdb_id, 0)
		FROM media_server_items i JOIN media_servers s ON s.id = i.server_id WHERE s.machine_id = ?`, plexfake.HomeMachineID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var key, typ, match string
		var id int
		if err := rows.Scan(&key, &typ, &match, &id); err != nil {
			t.Fatal(err)
		}
		out = append(out, key+" "+typ+" "+match+" "+strconv.Itoa(id))
	}
	sort.Strings(out)
	return out
}

func hasItem(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

// fixMatch changes what the fake Plex says an item of the home server is.
func (e *testEnv) fixMatch(t *testing.T, key, guid string, guids []string, year *int) {
	t.Helper()
	if err := e.plex.Match(plexfake.Control{Server: plexfake.Home, Key: key, GUID: guid, GUIDs: guids, Year: year}); err != nil {
		t.Fatal(err)
	}
}

func intp(n int) *int { return &n }

func TestMediaSyncMatchesEveryWay(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	connectPlex(t, anna)

	// What Plex would say without its agent's ids: the two Total Recalls
	// with only a title and a year; Solaris without a year; Interstellar on
	// the old IMDb agent; Severance with only its TVDB id. The home video
	// has no ids at all; the rest keep TMDB's ids.
	env.fixMatch(t, plexfake.KeyTotalRecall, "", nil, nil)
	env.fixMatch(t, plexfake.KeyTotalRecall2, "", nil, nil)
	env.fixMatch(t, plexfake.KeySolaris, "", nil, intp(0))
	env.fixMatch(t, plexfake.KeyInterstellar, "com.plexapp.agents.imdb://tt0816692?lang=en", nil, nil)
	env.fixMatch(t, plexfake.KeySeverance, "plex://show/5f5c1d1e6c4a0f002d8c9b11", []string{"tvdb://371980"}, nil)

	// Connecting asked for the first sync.
	if st := mediaStatus(t, anna); !st.Syncing || st.Accounts[0].SyncedAt != nil {
		t.Fatalf("after connecting: %+v", st)
	}
	// Without a TMDB key only TMDB's own ids match; the rest wait.
	env.sync(t)
	st := mediaStatus(t, anna)
	if st.Syncing || st.Accounts[0].SyncedAt == nil || st.Unmatched != 0 {
		t.Fatalf("after the first sync: %+v", st)
	}
	if u := unmatched(t, anna); len(u.Items) != 0 || env.pending(t) != 6 {
		t.Fatalf("without a key: %+v", u)
	}
	items := env.homeItems(t)
	if !hasItem(items, "1 movie ids 329865") || !hasItem(items, "7 movie - 0") || !hasItem(items, "11 show ids 1396") {
		t.Fatalf("items: %v", items)
	}

	if resp := putTMDBKey(admin, t, tmdbfake.ValidAPIKey); resp.StatusCode != http.StatusOK {
		t.Fatalf("key: %d", resp.StatusCode)
	}
	resp := anna.do(t, http.MethodPost, "/api/me/media/sync", nil)
	expectStatus(t, resp, http.StatusAccepted)
	var asked mediaAnswer
	if err := json.Unmarshal(readMediaBody(t, resp), &asked); err != nil || !asked.Syncing {
		t.Fatalf("sync now: %+v %v", asked, err)
	}
	env.media.SyncDue(context.Background(), slog.New(slog.DiscardHandler), time.Hour)

	items = env.homeItems(t)
	for _, want := range []string{
		"5 movie found 157336", // the IMDb id through TMDB's find
		"17 show found 95396",  // the TVDB id through TMDB's find
		"7 movie search 861",   // Total Recall (1990) by title and year
		"8 movie search 64635", // Total Recall (2012) by title and year
		"6 movie none 0",       // Solaris without a year
		"3 movie none 0",       // the home video
		"2 movie ids 438631",   // TMDB's own id
		"12 episode - 62085",   // an episode keeps TMDB's episode id, and follows its show
		"18 episode - 4101",
	} {
		if !hasItem(items, want) {
			t.Errorf("no %q in %v", want, items)
		}
	}
	if len(items) != 19 {
		t.Errorf("%d items stored, want 19 (10 movies, 2 shows, 7 episodes): %v", len(items), items)
	}

	st = mediaStatus(t, anna)
	if st.Syncing || st.Unmatched != 2 {
		t.Fatalf("after sync now: %+v", st)
	}
	var libs []string
	for _, sv := range st.Accounts[0].Servers {
		if sv.SyncedAt == nil {
			t.Errorf("server %s never synced", sv.Name)
		}
		for _, l := range sv.Libraries {
			libs = append(libs, l.Title+" "+strconv.Itoa(l.Items))
		}
	}
	if got := strings.Join(libs, ", "); got != "Movies 1, Family Movies 2, Movies 8, Music 0, Photos 0, TV Shows 2" {
		t.Errorf("libraries: %s", got)
	}
	u := unmatched(t, anna)
	if got := u.describe(); env.pending(t) != 0 || got != "Movies/Framepage Home Video (2019) no_ids; Movies/Solaris no_year: Solaris 1972, Solaris 2002" {
		t.Fatalf("unmatched: %s (pending %d)", got, env.pending(t))
	}
	if f := u.Items[0].File; f == nil || *f != "/media/movies/Framepage Home Video (2019)/Framepage Home Video.mkv" || u.Items[0].Server != "Example Home" {
		t.Errorf("home video: %+v", u.Items[0])
	}

	// Pages read only the database.
	before := tmdbfake.Requests.Load()
	mediaStatus(t, anna)
	unmatched(t, anna)
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("the pages asked TMDB %d times", n)
	}
}

func TestMediaSyncAgainUpdatesInPlace(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	if resp := putTMDBKey(admin, t, tmdbfake.ValidAPIKey); resp.StatusCode != http.StatusOK {
		t.Fatalf("key: %d", resp.StatusCode)
	}
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	connectPlex(t, anna)
	env.fixMatch(t, plexfake.KeySolaris, "", nil, intp(0))
	env.sync(t)
	first := env.homeItems(t)
	var ids1 []int64
	rows, err := env.db.Query(`SELECT id FROM media_server_items ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		ids1 = append(ids1, id)
	}
	rows.Close()

	// Nothing changed on the server: nothing is added twice, and TMDB is
	// not asked again about what is not matched.
	before := tmdbfake.Requests.Load()
	env.sync(t)
	if again := env.homeItems(t); strings.Join(again, "|") != strings.Join(first, "|") {
		t.Fatalf("a second sync changed the items:\n%v\n%v", first, again)
	}
	var n int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_server_items`).Scan(&n); err != nil || n != len(ids1) {
		t.Fatalf("%d items after the second sync, want %d (%v)", n, len(ids1), err)
	}
	if asked := tmdbfake.Requests.Load() - before; asked != 0 {
		t.Errorf("the second sync asked TMDB %d times", asked)
	}

	// Removed from the server: a movie, and a show with its episodes. Solaris
	// gets its year in Plex and is matched by it.
	if err := env.plex.Delete(plexfake.Control{Server: plexfake.Home, Key: plexfake.KeyDune}); err != nil {
		t.Fatal(err)
	}
	if err := env.plex.Delete(plexfake.Control{Server: plexfake.Home, Key: plexfake.KeyBreakingBad}); err != nil {
		t.Fatal(err)
	}
	env.fixMatch(t, plexfake.KeySolaris, "", nil, intp(1972))
	env.sync(t)
	items := env.homeItems(t)
	for _, gone := range []string{"2 movie ids 438631", "11 show ids 1396", "12 episode - 62085"} {
		if hasItem(items, gone) {
			t.Errorf("%q is still stored", gone)
		}
	}
	if !hasItem(items, "6 movie search 593") || !hasItem(items, "18 episode - 4101") || len(items) != 12 {
		t.Errorf("after the removal: %v", items)
	}
	if u := unmatched(t, anna); u.describe() != "Movies/Framepage Home Video (2019) no_ids" {
		t.Errorf("unmatched: %s", u.describe())
	}
}

func TestMediaSyncTokenRefusedForgetsAccess(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	connectPlex(t, anna)
	if resp := putTMDBKey(admin, t, tmdbfake.ValidAPIKey); resp.StatusCode != http.StatusOK {
		t.Fatalf("key: %d", resp.StatusCode)
	}
	env.sync(t)
	if u := unmatched(t, anna); len(u.Items) != 1 {
		t.Fatalf("before: %s", u.describe())
	}

	// The home server refuses the account while its items are read (the
	// sections still answer, so the servers' check passes).
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasPrefix(r.URL.Path, "/plex/home/library/sections/") && strings.HasSuffix(r.URL.Path, "/all") {
			w.WriteHeader(http.StatusUnauthorized)
			return true
		}
		return false
	})
	env.sync(t)
	st := mediaStatus(t, anna)
	for _, sv := range st.Accounts[0].Servers {
		if sv.Name != "Example Home" {
			continue
		}
		if sv.Error == nil || *sv.Error != "token_refused" || len(sv.Libraries) != 0 {
			t.Fatalf("home server after a refused token: %+v", sv)
		}
	}
	if items := env.homeItems(t); len(items) != 0 {
		t.Errorf("the items of a server no account can open stay: %v", items)
	}
	if u := unmatched(t, anna); len(u.Items) != 0 || st.Unmatched != 0 {
		t.Errorf("unmatched after a refused token: %s", u.describe())
	}

	// The whole server refuses the account: the check marks it, the
	// libraries read before are not listed again.
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasPrefix(r.URL.Path, "/plex/home/library/") {
			w.WriteHeader(http.StatusUnauthorized)
			return true
		}
		return false
	})
	env.sync(t)
	for _, sv := range mediaStatus(t, anna).Accounts[0].Servers {
		if sv.Name == "Example Home" && (sv.Error == nil || *sv.Error != "token_refused" || len(sv.Libraries) != 0) {
			t.Fatalf("home server: %+v", sv)
		}
	}

	// It takes the token again: everything comes back.
	env.setPlexHook(nil)
	env.sync(t)
	for _, sv := range mediaStatus(t, anna).Accounts[0].Servers {
		if sv.Name == "Example Home" && (sv.Error != nil || len(sv.Libraries) != 5) {
			t.Fatalf("home server back: %+v", sv)
		}
	}
	if items := env.homeItems(t); len(items) != 19 {
		t.Errorf("%d items back, want 19", len(items))
	}
}

func TestMediaSyncSkipsBlockedAccounts(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	connectPlex(t, anna)
	if _, err := env.db.Exec(`UPDATE accounts SET blocked_at = ? WHERE email = 'anna@example.com'`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	env.sync(t)
	var n int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_server_items`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a blocked user's servers were read: %d items (%v)", n, err)
	}
	var synced *string
	if err := env.db.QueryRow(`SELECT synced_at FROM media_server_accounts`).Scan(&synced); err != nil || synced != nil {
		t.Fatalf("a blocked user's account was synced: %v %v", synced, err)
	}

	// Unblocked, the next round reads them.
	if _, err := env.db.Exec(`UPDATE accounts SET blocked_at = NULL`); err != nil {
		t.Fatal(err)
	}
	env.sync(t)
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_server_items`).Scan(&n); err != nil || n == 0 {
		t.Fatalf("after unblocking: %d items (%v)", n, err)
	}
}

func TestMediaSyncNowNeedsASession(t *testing.T) {
	env := newTestEnv(t)
	expectError(t, env.newClient().do(t, http.MethodPost, "/api/me/media/sync", nil), http.StatusUnauthorized, "unauthenticated")

	// A user without Plex: nothing to sync, nothing waits.
	admin := env.setupAdmin(t)
	resp := admin.do(t, http.MethodPost, "/api/me/media/sync", nil)
	expectStatus(t, resp, http.StatusAccepted)
	env.sync(t)
	if st := mediaStatus(t, admin); st.Syncing || len(st.Accounts) != 0 {
		t.Fatalf("after: %+v", st)
	}
	if u := unmatched(t, admin); len(u.Items) != 0 || env.pending(t) != 0 {
		t.Fatalf("unmatched: %+v", u)
	}
}

// A database that fails while the sync state or the not-matched list is
// read answers 500, without details.
func TestMediaSyncDatabaseErrors(t *testing.T) {
	for _, tc := range []struct{ method, verb, path string }{
		{"MediaUnmatchedCount", http.MethodGet, "/api/me/media"},
		{"MediaUnmatchedCount", http.MethodPost, "/api/me/media/sync"},
	} {
		t.Run(tc.method+" "+tc.verb+" "+tc.path, func(t *testing.T) {
			env, fs := newFlakyEnv(t)
			admin := env.setupAdmin(t)
			fs.set(tc.method, true)
			expectInternal(t, admin.do(t, tc.verb, tc.path, nil))
			fs.set(tc.method, false)
			expectStatus(t, admin.do(t, tc.verb, tc.path, nil), map[string]int{http.MethodGet: http.StatusOK, http.MethodPost: http.StatusAccepted}[tc.verb])
		})
	}
}

// Another user's sync read all of an account's libraries after the
// account's own sync: its last sync is when they were read.
func TestMediaSyncAccountFreshFromOthersReads(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	connectPlex(t, anna)
	env.sync(t)
	own := "2026-12-01T09:00:00.000Z"
	if _, err := env.db.Exec(`UPDATE media_server_accounts SET synced_at = ?`, own); err != nil {
		t.Fatal(err)
	}
	st := mediaStatus(t, anna)
	got := st.Accounts[0].SyncedAt
	if got == nil || sameTime(t, *got, own) {
		t.Fatalf("account synced at %v: want the time its libraries were read", got)
	}
	for _, sv := range st.Accounts[0].Servers {
		// As times: the strings drop trailing zeros of the fraction (".5Z" vs ".55Z").
		if sv.Error == nil && (sv.SyncedAt == nil || mustTime(t, *got).After(mustTime(t, *sv.SyncedAt))) {
			t.Fatalf("account synced at %s, after its server %s (%v)", *got, sv.Name, sv.SyncedAt)
		}
	}

	// Libraries that were never read keep the account's own time.
	if _, err := env.db.Exec(`UPDATE media_libraries SET synced_at = NULL WHERE key = (SELECT min(key) FROM media_libraries)`); err != nil {
		t.Fatal(err)
	}
	if got := mediaStatus(t, anna).Accounts[0].SyncedAt; got == nil || !sameTime(t, *got, own) {
		t.Fatalf("with a library never read: %v, want %s", got, own)
	}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func sameTime(t *testing.T, a, b string) bool {
	t.Helper()
	ta, err := time.Parse(time.RFC3339Nano, a)
	if err != nil {
		t.Fatal(err)
	}
	tb, err := time.Parse(time.RFC3339Nano, b)
	if err != nil {
		t.Fatal(err)
	}
	return ta.Equal(tb)
}
