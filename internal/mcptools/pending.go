package mcptools

import (
	"sync"
	"time"
)

// pendingTTL is how long a search result's id stays usable.
const pendingTTL = time.Hour

// PendingIDs remembers which TMDB movie an id came from, for movies a search
// found that the catalog doesn't have yet. Their public id is known in advance
// (it is derived from the TMDB id), but nothing in the catalog says what it
// means until the movie is imported, so the server keeps it here for an hour.
// It lives in memory only: after a restart the model searches again.
type PendingIDs struct {
	// Now returns the current time; nil means time.Now.
	Now func() time.Time

	mu sync.Mutex
	m  map[string]pendingID
}

type pendingID struct {
	tmdbID  int
	expires time.Time
}

func (p *PendingIDs) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// Put remembers that publicID is the movie with this TMDB id.
func (p *PendingIDs) Put(publicID string, tmdbID int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if p.m == nil {
		p.m = map[string]pendingID{}
	}
	for k, v := range p.m { // expired ones go, so the map can't grow without end
		if now.After(v.expires) {
			delete(p.m, k)
		}
	}
	p.m[publicID] = pendingID{tmdbID, now.Add(pendingTTL)}
}

// Get returns the TMDB id behind publicID, if it was remembered and hasn't expired.
func (p *PendingIDs) Get(publicID string) (int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.m[publicID]
	if !ok || p.now().After(v.expires) {
		delete(p.m, publicID)
		return 0, false
	}
	return v.tmdbID, true
}
