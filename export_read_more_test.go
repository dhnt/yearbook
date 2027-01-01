package main

import (
	"bytes"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpecialCardReadMoreLinks(t *testing.T) {
	for _, tc := range []struct {
		name, kind, url, wantHref string
		want                      bool
	}{
		{"intro", "intro", "https://example.org/features?a=1&b=2", "https://example.org/features?a=1&amp;b=2", true},
		{"next", "next", "https://example.org/features", "https://example.org/features", true},
		{"intro without URL", "intro", "", "", false},
		{"next without URL", "next", "", "", false},
		{"ordinary card", "post", "https://example.org/features", "", false},
		{"unsafe intro URL", "intro", "javascript:alert(1)", "#ZgotmplZ", true},
		{"unsafe next URL", "next", "javascript:alert(1)", "#ZgotmplZ", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Direct rendering tests escaping without entering real approval state.
			c := Card{ID: "synthetic", Kind: tc.kind, Month: "2026-01", Title: "Fixture", Body: []string{"Visible body."}, URL: tc.url}
			var b bytes.Buffer
			if err := exportTmpl.Execute(&b, makeTilePage(2026, "Fixture", []Card{c})); err != nil {
				t.Fatal(err)
			}
			h := b.String()
			const start = `<p class="read-more">`
			at := strings.Index(h, start)
			if (at >= 0) != tc.want {
				t.Fatalf("visible link presence = %v, want %v", at >= 0, tc.want)
			}
			if !tc.want {
				return
			}
			want := start + `<a href="` + tc.wantHref + `" rel="noopener noreferrer" aria-label="Read more: Fixture">Read more</a></p>`
			if strings.Count(h, `href="`+tc.wantHref+`"`) != 1 {
				t.Fatal("duplicate hidden link")
			}
			if !strings.Contains(h, want) {
				t.Fatal("link missing, hidden, unescaped or without relation policy")
			}
			if at < strings.Index(h, "Visible body.") || at > strings.Index(h, "</article>") {
				t.Fatal("link is not below text inside the card")
			}
			if strings.Contains(h, `href="javascript:`) {
				t.Fatal("unsafe URL escaped boundary")
			}
		})
	}
}

func TestSpecialCardReviewShowsURLAndEveryParagraph(t *testing.T) {
	for _, kind := range []string{"intro", "highlight", "next"} {
		t.Run(kind, func(t *testing.T) {
			c := Card{ID: "w-" + kind, Kind: kind, Month: "2026-01", Title: "Fixture", Body: []string{"First visible paragraph.", "Second visible paragraph."}, URL: "https://example.org/features", Status: "private"}
			st := &State{Schema: schema, Year: 2026, Title: "Fixture", Cards: []Card{c}}
			scrubCard(st.scrubber(), &st.Cards[0])
			path := filepath.Join(t.TempDir(), "state.json")
			if err := saveState(path, st); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			newReviewer(path, "127.0.0.1:8426").page(w, "")
			h := w.Body.String()
			want := `<a href="https://example.org/features" rel="noopener noreferrer">https://example.org/features</a>`
			at := strings.Index(h, want)
			if at < 0 {
				t.Fatal("full review URL missing")
			}
			if strings.Index(h[at:], `<form method="post" action="/card"`) < 0 {
				t.Fatal("URL not before approval")
			}
			if !strings.Contains(h, "First visible paragraph.\n\nSecond visible paragraph.") {
				t.Fatal("review omitted a paragraph")
			}
		})
	}
}
func TestToolFooterContextIsGeneric(t *testing.T) {
	var b bytes.Buffer
	if err := exportTmpl.Execute(&b, makeTilePage(2024, "A different person's year", nil)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "designed for general use and first built for the DEV New Year Challenge 2026. Built on") {
		t.Fatal("missing tool provenance")
	}
}
