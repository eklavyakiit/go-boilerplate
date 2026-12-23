package utils

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	for _, c := range []struct {
		body, contentType string
		limit             int64
		code              int
	}{
		{`{"value":1}`, "application/json", 100, 0},
		{`{"value":1} {}`, "application/json", 100, 400},
		{`{"other":1}`, "application/json", 100, 400},
		{`{"value":1}`, "text/plain", 100, 415},
		{`{"value":1}`, "application/json", 2, 413},
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(c.body))
		r.Header.Set("Content-Type", c.contentType)
		r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, c.limit)
		var dst struct {
			Value int `json:"value"`
		}
		err := DecodeJSON(r, &dst)
		var p *Problem
		if c.code == 0 && err != nil || c.code != 0 && (!errors.As(err, &p) || p.Status != c.code) {
			t.Errorf("%s: %v", c.body, err)
		}
	}
}
