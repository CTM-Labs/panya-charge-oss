package webui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestConfigSaveLiveRegion(t *testing.T) {
	t.Parallel()

	srv := NewServer(setupTestConfig(t), ":0", "", true, nil)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("Accept", "text/html")
	srv.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/config status = %d, want 200", rec.Code)
	}
	for _, want := range []string{
		`hx-target="#result"`,
		`id="result" aria-live="polite" aria-atomic="true"`,
		`addEventListener('htmx:beforeSwap'`,
		`detail.target.id === 'result' && detail.isError`,
		`detail.shouldSwap = true`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("config page missing %q", want)
		}
	}
}

func TestConfigSaveHTMXErrorFragments(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		form        string
		breakConfig bool
		code        int
		message     string
	}{
		{"bad form", "invalid=%ZZ", false, http.StatusBadRequest, "parse form:"},
		{"invalid config file", "", true, http.StatusInternalServerError, "internal server error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath := setupTestConfig(t)
			srv := NewServer(cfgPath, ":0", "", true, nil)
			if tc.breakConfig {
				if err := os.WriteFile(cfgPath, []byte("invalid: ["), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			req := httptest.NewRequest(http.MethodPost, "/api/config", strings.NewReader(tc.form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("HX-Request", "true")
			rec := httptest.NewRecorder()
			srv.mux.ServeHTTP(rec, req)

			if rec.Code != tc.code {
				t.Fatalf("POST /api/config status = %d, want %d: %s", rec.Code, tc.code, rec.Body.String())
			}
			if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q, want HTML fragment", got)
			}
			if want := `<div class="frag-error">` + tc.message; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("response missing error fragment %q: %s", want, rec.Body.String())
			}
		})
	}
}
