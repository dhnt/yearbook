package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewReferrerPolicyKeepsStrictRequestGuards(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "state.json")
	st := demoState(2026)
	if err := saveState(path, st); err != nil {
		t.Fatal(err)
	}
	host := "127.0.0.1:8426"
	rv := newReviewer(path, host)
	get := httptest.NewRecorder()
	rv.ServeHTTP(get, httptest.NewRequest("GET", "http://"+host+"/", nil))
	if got := get.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Fatalf("review policy %q", got)
	}
	if strings.Contains(get.Body.String(), `<meta name="referrer" content="no-referrer">`) {
		t.Fatal("review meta overrides same-origin policy")
	}
	id := st.Cards[0].ID
	hash := st.Cards[0].Hash
	for _, tc := range []struct{ name, origin, requestHost, token string }{
		{"null", "null", host, rv.token}, {"foreign", "https://outside.invalid", host, rv.token},
		{"other-loopback-port", "http://127.0.0.1:8427", host, rv.token},
		{"wrong-host", "http://" + host, "outside.invalid", rv.token},
		{"missing-token", "http://" + host, host, ""}, {"bad-token", "http://" + host, host, "not-the-page-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := url.Values{"id": {id}, "hash": {hash}, "status": {"approved"}, "token": {tc.token}}
			req := httptest.NewRequest("POST", "http://"+host+"/card", strings.NewReader(values.Encode()))
			req.Host = tc.requestHost
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			rv.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("guard allowed request: %d", w.Code)
			}
			current, err := loadState(path)
			if err != nil || current.card(id).Status != "private" {
				t.Fatal("guarded request changed state")
			}
		})
	}
	for _, status := range []string{"approved", "private"} {
		values := url.Values{"id": {id}, "hash": {hash}, "status": {status}, "token": {rv.token}}
		req := httptest.NewRequest("POST", "http://"+host+"/card", strings.NewReader(values.Encode()))
		req.Header.Set("Origin", "http://"+host)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		rv.ServeHTTP(w, req)
		current, err := loadState(path)
		if w.Code != 303 || err != nil || current.card(id).Status != status {
			t.Fatalf("same-origin transition %s failed", status)
		}
	}
	// Export remains non-referring; the response-policy repair is review only.
	st.Cards[0].Status = "approved"
	b, refused, err := Export(st)
	if err != nil || len(refused) != 0 || !strings.Contains(string(b), `<meta name="referrer" content="no-referrer">`) {
		t.Fatal("export policy changed")
	}
}
