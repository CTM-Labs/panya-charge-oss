package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CTM-Labs/panya-charge-oss/pkg/csms"
)

type statusWithCharger struct{ stubStatusProvider }

func (statusWithCharger) Chargers() []csms.ChargerInfo {
	return []csms.ChargerInfo{{ID: "test-charger"}}
}

func TestStatusPageAccessibility(t *testing.T) {
	srv := NewServer(setupTestConfig(t), ":0", "test-token", true, nil)
	srv.WithStatus(statusWithCharger{}, 8887, "/{ws}")
	for _, prefix := range []string{"", "/api/hassio_ingress/example"} {
		req := httptest.NewRequest(http.MethodGet, "/status", nil)
		req.Header.Set("X-Ingress-Path", prefix)
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, req)
		body := rec.Body.String()
		for _, want := range []string{
			`href="` + prefix + `/status" class="refresh-link"`,
			`src="` + prefix + `/static/htmx.min.js"`,
			`hx-get="` + prefix + `/status/fragment"`,
			`hx-trigger="every 10s"`, `<th scope="col">ID</th>`,
		} {
			if rec.Code != http.StatusOK || !strings.Contains(body, want) {
				t.Errorf("prefix %q: status %d, missing %q", prefix, rec.Code, want)
			}
		}
		if strings.Contains(body, `http-equiv="refresh"`) {
			t.Error("status page still triggers a full-page refresh")
		}
	}
}

func TestStatusFragmentRendersOnlyLiveDetails(t *testing.T) {
	srv := NewServer(setupTestConfig(t), ":0", "test-token", true, nil)
	srv.WithStatus(statusWithCharger{}, 8887, "/{ws}")
	req := httptest.NewRequest(http.MethodGet, "/status/fragment", nil)
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(body, "test-charger") || !strings.Contains(body, `<th scope="col">ID</th>`) {
		t.Errorf("unexpected status fragment: %d %s", rec.Code, body)
	}
	for _, unwanted := range []string{"<!doctype", "copy-ocpp-url", "status-details"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("fragment includes page chrome: %q", unwanted)
		}
	}
}
