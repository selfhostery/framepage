package store

import "context"

// mediaServerItemType is the media_server_items type of a catalog title type.
func mediaServerItemType(titleType string) string {
	if titleType == TitleTypeSeries {
		return "show"
	}
	return "movie"
}

// MediaOnServer is a place where a title is on a server the user can open.
type MediaOnServer struct {
	ServerID  int64
	Kind      string // "plex"
	MachineID string
	Name      string // the server's name
	ItemKey   string // the item's id on the server
}

// MediaOnServers lists the servers where the title (type and TMDB id) is,
// one entry per server, by name. Only matched items in libraries the user
// can open count (accountLibraries): when it can't be known for sure that an
// account may open a library (the server didn't answer, the token was
// refused), nothing is listed. Nothing here asks a server.
func (s *Store) MediaOnServers(ctx context.Context, accountID int64, titleType string, tmdbID int) ([]MediaOnServer, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH libs AS (`+accountLibraries+`)
		SELECT sv.id, sv.kind, sv.machine_id, sv.name, i.external_key
		FROM libs JOIN media_server_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
		JOIN media_servers sv ON sv.id = i.server_id
		WHERE i.type = ? AND i.tmdb_id = ? AND i.match IN ('ids', 'found', 'search')
		ORDER BY sv.name COLLATE NOCASE, sv.id, i.id`, accountID, mediaServerItemType(titleType), tmdbID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MediaOnServer
	for rows.Next() {
		var m MediaOnServer
		if err := rows.Scan(&m.ServerID, &m.Kind, &m.MachineID, &m.Name, &m.ItemKey); err != nil {
			return nil, err
		}
		if n := len(out); n > 0 && out[n-1].ServerID == m.ServerID {
			continue // the same title twice on one server: the first
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MediaOnServerTitles returns the ids of the titles of one type that are on a
// server the user can open (see MediaOnServers), and whether the user can
// open any library at all.
func (s *Store) MediaOnServerTitles(ctx context.Context, accountID int64, titleType string) (map[int64]bool, bool, error) {
	var libs int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (`+accountLibraries+`)`, accountID).Scan(&libs); err != nil {
		return nil, false, err
	}
	out := map[int64]bool{}
	if libs == 0 {
		return out, false, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		WITH libs AS (`+accountLibraries+`)
		SELECT DISTINCT t.id
		FROM libs JOIN media_server_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
		JOIN titles t ON t.type = ? AND t.tmdb_id = i.tmdb_id
		WHERE i.type = ? AND i.match IN ('ids', 'found', 'search')`, accountID, titleType, mediaServerItemType(titleType))
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, false, err
		}
		out[id] = true
	}
	return out, true, rows.Err()
}
