package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrConflict     = errors.New("request conflicts with an existing resource")
	ErrUnauthorized = errors.New("invalid credentials or session")
	ErrUnavailable  = errors.New("service temporarily unavailable")
)

type Problem struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (p *Problem) Error() string { return p.Message }
func Invalid(field, reason string) error {
	return &Problem{http.StatusBadRequest, "validation_error", "invalid request", map[string]string{field: reason}}
}

func WriteJSON(w http.ResponseWriter, status int, data any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(data)
}

type requestIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}
func RequestID(ctx context.Context) string { id, _ := ctx.Value(requestIDKey{}).(string); return id }

func WriteError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	var p *Problem
	switch {
	case errors.As(err, &p):
	case errors.Is(err, ErrNotFound):
		p = &Problem{404, "not_found", "resource not found", nil}
	case errors.Is(err, ErrConflict):
		p = &Problem{409, "conflict", "request conflicts with an existing resource", nil}
	case errors.Is(err, ErrUnauthorized):
		p = &Problem{401, "unauthorized", "invalid credentials or session", nil}
	case errors.Is(err, ErrUnavailable):
		p = &Problem{503, "unavailable", "service temporarily unavailable", nil}
	case errors.Is(err, context.DeadlineExceeded):
		p = &Problem{504, "timeout", "request timed out", nil}
	default:
		var safe interface{ SafeDetails() string }
		detail := fmt.Sprintf("%T", err)
		if errors.As(err, &safe) {
			detail = safe.SafeDetails()
		}
		log.ErrorContext(r.Context(), "request failed", "request_id", RequestID(r.Context()), "detail", detail)
		p = &Problem{500, "internal_error", "internal server error", nil}
	}
	if p.Status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	_ = WriteJSON(w, p.Status, map[string]any{"error": p, "request_id": RequestID(r.Context())})
}
func DecodeJSON(r *http.Request, dst any) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return &Problem{415, "unsupported_media_type", "expected application/json", nil}
	}
	decoder := json.NewDecoder(r.Body)
	var object json.RawMessage
	if err := decoder.Decode(&object); err != nil {
		return jsonError(err)
	}
	if len(object) == 0 || object[0] != '{' {
		return Invalid("body", "expected a JSON object")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err != nil {
			return jsonError(err)
		}
		return Invalid("body", "expected exactly one JSON object")
	}
	strict := json.NewDecoder(bytes.NewReader(object))
	strict.DisallowUnknownFields()
	if err := strict.Decode(dst); err != nil {
		return jsonError(err)
	}
	return nil
}
func jsonError(err error) error {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return &Problem{413, "body_too_large", "request body exceeds the size limit", nil}
	}
	return Invalid("body", "expected a valid JSON object with known fields")
}
