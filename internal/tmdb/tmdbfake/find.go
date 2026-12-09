package tmdbfake

import (
	"net/http"
	"strconv"
)

// registerFind serves /find/{id}: a movie or a series by its IMDb id
// (external_source=imdb_id) or a series by its TVDB id (tvdb_id). An id the
// fake doesn't know gives empty lists, like the real API.
func registerFind(mux *http.ServeMux) {
	mux.HandleFunc("GET /3/find/{id}", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		id, lang := r.PathValue("id"), r.URL.Query().Get("language")
		movies, series := []map[string]any{}, []map[string]any{}
		switch r.URL.Query().Get("external_source") {
		case "imdb_id":
			for _, m := range Movies {
				if m.IMDbID != "" && m.IMDbID == id {
					movies = append(movies, movieResultJSON(m, lang))
				}
			}
			for _, s := range SeriesList {
				if s.IMDbID != "" && s.IMDbID == id {
					series = append(series, seriesResultJSON(s, lang))
				}
			}
		case "tvdb_id":
			n, _ := strconv.Atoi(id)
			for _, s := range SeriesList {
				if s.TVDBID != 0 && s.TVDBID == n {
					series = append(series, seriesResultJSON(s, lang))
				}
			}
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "status_code": 7, "status_message": "Invalid external source."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"movie_results": movies, "tv_results": series, "person_results": []any{},
			"tv_episode_results": []any{}, "tv_season_results": []any{},
		})
	})
}
