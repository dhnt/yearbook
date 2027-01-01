package main

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorialMonthStatsReviewAndExport(t *testing.T) {
	for _, stats := range []Stats{{}, {Commits: 2, Projects: 1, Fixes: 1}} {
		st := &State{Schema: schema, Year: 2026, Title: "Editorial fixture", Cards: []Card{{ID: "m-2026-01", Kind: "month", Month: "2026-01", Title: "January", Body: []string{"A synthetic editorial note."}, Stats: stats, Status: "private"}}}
		scrubCard(NewScrubber(nil), &st.Cards[0])
		path := filepath.Join(t.TempDir(), "state.json")
		if err := saveState(path, st); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		newReviewer(path, "127.0.0.1:8426").page(w, "")
		st.Cards[0].Status = "approved" // synthetic fixture only, never a real approval
		exported, refused, err := Export(st)
		if err != nil || len(refused) != 0 {
			t.Fatalf("export %v %v", refused, err)
		}
		for _, page := range []string{w.Body.String(), string(exported)} {
			has := strings.Contains(page, `<ul class="chips">`)
			if stats.Commits == 0 {
				if has || strings.Contains(page, "0 commits") || strings.Contains(page, "0 projects") {
					t.Fatal("empty stats shown")
				}
			} else if !has || !strings.Contains(page, "2 commits") || !strings.Contains(page, "1 project") {
				t.Fatal("nonzero stats hidden")
			}
		}
	}
}

func TestDevelopmentTagsAreLabeledMilestones(t *testing.T) {
	st := &State{Schema: schema, Year: 2026, Title: "Synthetic development milestone", Cards: []Card{{ID: "t-test", Kind: "milestone", Month: "2026-05", Title: "sample v1.0.0-rc.1", Body: []string{"Development tag, not a shipped release."}, Status: "approved"}}}
	scrubCard(NewScrubber(nil), &st.Cards[0])
	st.Cards[0].Status = "approved"
	b, refused, err := Export(st)
	if err != nil || len(refused) != 0 {
		t.Fatalf("export %v %v", refused, err)
	}
	if !strings.Contains(string(b), `data-tile="1"`) || strings.Contains(string(b), "</b>shipped") || strings.Contains(string(b), `<span class="kind">Shipped</span>`) {
		t.Fatal("development tags described as shipped")
	}
}
