package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"geofence-api/internal/store"
)

type contextKey string

const startTimeKey contextKey = "requestStart"

// requestStart returns when the request entered the server.
func requestStart(ctx context.Context) time.Time {
	if t, ok := ctx.Value(startTimeKey).(time.Time); ok {
		return t
	}
	return time.Now()
}

// writeJSON writes payload (which must encode to a JSON object) with a
// "time_ns" field appended: the nanoseconds elapsed since the request
// arrived, as a string. Every response of the API goes through here.
func writeJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil || len(body) < 2 || body[0] != '{' {
		slog.Error("encode response", "error", err, "path", r.URL.Path)
		status, body = http.StatusInternalServerError, []byte(`{"error":"internal server error"}`)
	}

	// Splice time_ns in as the last field of the object.
	out := make([]byte, 0, len(body)+40)
	out = append(out, body[:len(body)-1]...)
	if len(body) > 2 {
		out = append(out, ',')
	}
	out = append(out, `"time_ns":"`...)
	out = strconv.AppendInt(out, time.Since(requestStart(r.Context())).Nanoseconds(), 10)
	out = append(out, `"}`...)

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(out)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, message string) {
	writeJSON(w, r, status, map[string]string{"error": message})
}

// writeStoreError maps store errors to HTTP statuses.
func writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, r, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrConflict):
		writeError(w, r, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrInvalidPolygon):
		writeError(w, r, http.StatusBadRequest, "coordinates do not form a valid polygon")
	case errors.Is(err, context.Canceled):
		// The client went away; nobody is listening for a response.
	default:
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeError(w, r, http.StatusInternalServerError, "internal server error")
	}
}

const maxBodyBytes = 1 << 20 // 1 MiB

// decodeJSON reads the request body into dst. On failure it writes a 400
// response and returns false.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(dst); err != nil {
		var typeErr *json.UnmarshalTypeError
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			writeError(w, r, http.StatusRequestEntityTooLarge, "request body is too large")
		case errors.As(err, &typeErr) && typeErr.Field != "":
			writeError(w, r, http.StatusBadRequest, fmt.Sprintf("field %q has the wrong type", typeErr.Field))
		case errors.Is(err, io.EOF):
			writeError(w, r, http.StatusBadRequest, "request body is empty")
		default:
			writeError(w, r, http.StatusBadRequest, "request body must be valid JSON")
		}
		return false
	}
	if dec.More() {
		writeError(w, r, http.StatusBadRequest, "request body must contain a single JSON object")
		return false
	}
	return true
}

// parsePage reads limit and offset query parameters.
func parsePage(r *http.Request, defaultLimit, maxLimit int) (store.Page, error) {
	page := store.Page{Limit: defaultLimit}
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return page, errors.New("limit must be a positive whole number")
		}
		page.Limit = min(n, maxLimit)
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return page, errors.New("offset must be zero or a positive whole number")
		}
		page.Offset = n
	}
	return page, nil
}
