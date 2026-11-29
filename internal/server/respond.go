package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// apiError is the body of every non-2xx API response.
type apiError struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	// Code is stable and machine-readable (clients translate it), e.g. "not_found".
	Code    string `json:"code"`
	Message string `json:"message"`
	// Fields maps a request field to a problem code, for validation_failed.
	Fields map[string]string `json:"fields,omitempty"`
	// RetryAfter is in seconds, for too_many_attempts: when to try again.
	RetryAfter int `json:"retryAfter,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiError{Error: errorBody{Code: code, Message: message}})
}

func writeValidation(w http.ResponseWriter, fields map[string]string) {
	writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: errorBody{
		Code: "validation_failed", Message: "some fields are invalid", Fields: fields,
	}})
}

func (s *server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.Logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "internal server error")
}

func (s *server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "no such API endpoint")
}

const maxBodyBytes = 1 << 20

// decodeJSON reads a JSON body into dst. Unknown fields are rejected so typos
// in clients fail loudly. On failure it writes the 400 response and returns false.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		msg := "request body is not valid JSON"
		var mbe *http.MaxBytesError
		switch {
		case errors.As(err, &mbe):
			msg = "request body is too large"
		case errors.Is(err, io.EOF):
			msg = "request body is empty"
		case strings.HasPrefix(err.Error(), "json: unknown field"):
			msg = err.Error()
		}
		writeError(w, http.StatusBadRequest, "bad_request", msg)
		return false
	}
	// Only whitespace may follow the object: a second decode must hit EOF.
	// (dec.More() is not enough: it returns false on a stray ']' or '}'.)
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		msg := "request body must be a single JSON object"
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			msg = "request body is too large"
		}
		writeError(w, http.StatusBadRequest, "bad_request", msg)
		return false
	}
	return true
}
