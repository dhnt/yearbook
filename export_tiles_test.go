package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func tileFixture(id, kind, month string) Card {
	c := Card{ID: id, Kind: kind, Month: month, Title: "Synthetic title " + id, Body: []string{"First sentence " + id, "Second sentence " + id}, Status: "approved"}
	scrubCard(NewScrubber(nil), &c)
	c.Status = "approved"
	return c
}
func TestTileOrderAllSpecialLinesAndNoMutation(t *testing.T) {
	cards := []Card{tileFixture("n", "next", "2026-12"), tileFixture("b", "milestone", "2026-06"), tileFixture("a", "month", "2026-01"), tileFixture("c", "post", "2026-06"), tileFixture("h", "highlight", "2026-07"), tileFixture("i", "intro", "2026-01")}
	before := fmt.Sprintf("%#v", cards)
	d := makeTilePage(2026, "Fixture", cards)
	var ids []string
	for _, c := range d.Tiles {
		ids = append(ids, c.ID)
	}
	if !reflect.DeepEqual(ids, []string{"i", "h", "a", "b", "c", "n"}) {
		t.Fatal(ids)
	}
	if fmt.Sprintf("%#v", cards) != before {
		t.Fatal("input mutated")
	}
	var b bytes.Buffer
	if err := exportTmpl.Execute(&b, d); err != nil {
		t.Fatal(err)
	}
	for _, c := range cards {
		for _, line := range c.Body {
			if !strings.Contains(b.String(), line) {
				t.Fatalf("lost %q", line)
			}
		}
	}
	if strings.Contains(b.String(), "No cards approved") {
		t.Fatal("nonempty archive labelled empty")
	}
}
func TestTileCountsEmptyAndOpeningOnly(t *testing.T) {
	for _, n := range []int{0, 1, 3, 21, 60} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			st := &State{Year: 2026, Title: "Synthetic archive"}
			for i := 0; i < n; i++ {
				kind := "month"
				if i == 0 {
					kind = "intro"
				}
				st.Cards = append(st.Cards, tileFixture(fmt.Sprintf("c%d", i), kind, "2026-05"))
			}
			b, refused, err := Export(st)
			if err != nil || len(refused) > 0 {
				t.Fatal(err, refused)
			}
			if strings.Count(string(b), "data-tile=") != n {
				t.Fatal("wrong tile count")
			}
			if strings.Contains(string(b), "No cards approved") != (n == 0) {
				t.Fatal("wrong empty state")
			}
			if !strings.Contains(string(b), fmt.Sprintf("<b>%d</b>", n)) {
				t.Fatal("wrong visible count")
			}
		})
	}
}
func TestTilesEscapeContentAndLinks(t *testing.T) {
	// Direct renderer test keeps adversarial strings out of real approval state.
	c := Card{ID: `evil" onmouseover="x`, Kind: "post", Title: `<script>alert(1)</script>`, Body: []string{`<img src=x onerror=alert(1)>`}, URL: "javascript:alert(1)"}
	var b bytes.Buffer
	if err := exportTmpl.Execute(&b, makeTilePage(2026, "<bad>", []Card{c})); err != nil {
		t.Fatal(err)
	}
	h := b.String()
	for _, bad := range []string{`<script>`, `<img src=x`, `href="javascript:`, `data-card-id=`} {
		if strings.Contains(h, bad) {
			t.Fatal("unescaped", bad)
		}
	}
	if !strings.Contains(h, "#ZgotmplZ") || !strings.Contains(h, "&lt;bad&gt;") {
		t.Fatal("escaping missing")
	}
}
func TestTilesChartLongTextStatsAndBroke(t *testing.T) {
	c := tileFixture("chart", "chart", "2026-01")
	c.Weeks = []int{0, 1, 4, 2}
	c.Body = []string{strings.Repeat("long-word-", 1000)}
	c.Broke = []string{"An explicit lesson."}
	c.Stats = Stats{Commits: 7, Projects: 1, Fixes: 2}
	var b bytes.Buffer
	if err := exportTmpl.Execute(&b, makeTilePage(2026, "Fixture", []Card{c})); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{c.Body[0], c.Broke[0], `role="img"`, `aria-label="Commits per week.`, `overflow-wrap:anywhere`, `height:auto`} {
		if !strings.Contains(b.String(), want) {
			t.Fatal("missing", want)
		}
	}
}
func TestTilesDoNotChangeReviewDefinitions(t *testing.T) {
	// CSS remains root64f44d64; template intentionally adds visible word-card URLs before approval.
	if fmt.Sprintf("%x", sha256.Sum256([]byte(css))) != baselineCSSHash {
		t.Fatal("review CSS changed")
	}
	if fmt.Sprintf("%x", sha256.Sum256([]byte(pageTemplate))) != baselineTemplateHash {
		t.Fatal("review/shared template changed")
	}
}

const baselineCSSHash = "3b65f6037b5723c80f78e7c444cf31adb0d91facb92152c95a5d02611c8f49d7"
const baselineTemplateHash = "0c8f99e7ed134c3008db29a6a01bf12f157ef8720f8e91e27ab16152e02b33e0"

func TestExportOmitsInternalCardIdentifiers(t *testing.T) {
	st := &State{Year: 2026, Title: "Synthetic archive"}
	for _, id := range []string{"t-aabbccddeeaa", "p-bbccddeeffbb", "w-intro"} {
		c := Card{ID: id, Kind: "milestone", Month: "2026-06", Title: "A scrubbed public title", Body: []string{"Only the visible public words."}}
		scrubCard(NewScrubber(nil), &c)
		c.Status = "approved"
		st.Cards = append(st.Cards, c)
	}
	b, r, e := Export(st)
	if e != nil || len(r) > 0 {
		t.Fatal(e, r)
	}
	for _, c := range st.Cards {
		if strings.Contains(string(b), c.ID) {
			t.Fatal("internal id exported")
		}
	}
	if strings.Contains(string(b), "data-card-id") || strings.Count(string(b), "data-tile=") != 3 {
		t.Fatal("wrong public numbering")
	}
}
func TestExportStatsAreMonthOnly(t *testing.T) {
	for _, kind := range []string{"chart", "post", "milestone", "intro", "highlight", "next", "month"} {
		t.Run(kind, func(t *testing.T) {
			c := Card{ID: "fixture", Kind: kind, Month: "2026-06", Title: "Synthetic title", Body: []string{"A public note."}, Stats: Stats{Commits: 200, Projects: 17, Fixes: 19}}
			scrubCard(NewScrubber(nil), &c)
			c.Status = "approved"
			b, r, e := Export(&State{Year: 2026, Title: "Synthetic archive", Cards: []Card{c}})
			if e != nil || len(r) > 0 {
				t.Fatal(e, r)
			}
			for _, x := range []string{"200 commits", "17 projects", "19 fixes"} {
				if strings.Contains(string(b), x) != (kind == "month") {
					t.Fatal("unreviewed totals exposed or month totals lost", kind, x)
				}
			}
		})
	}
}
func TestSpecialTileLabelsAndPositionAreNotPlaceholderMonths(t *testing.T) {
	d := makeTilePage(2026, "Fixture", []Card{{ID: "chart", Kind: "chart", Month: "2026-12"}, {ID: "ordinary", Kind: "month", Month: "2026-01"}, {ID: "next", Kind: "next", Month: "2026-12"}, {ID: "highlight", Kind: "highlight", Month: "2026-01", Body: []string{"The day in August the greenhouse opened."}}, {ID: "intro", Kind: "intro", Month: "2026-01"}})
	var ids []string
	for _, c := range d.Tiles {
		ids = append(ids, c.ID)
		if c.Kind == "chart" && c.Label != "The year" {
			t.Fatal(c.Label)
		}
		if c.Kind == "highlight" && c.Label != "Highlight" {
			t.Fatal(c.Label)
		}
	}
	if !reflect.DeepEqual(ids, []string{"intro", "highlight", "ordinary", "chart", "next"}) {
		t.Fatal(ids)
	}
}
func TestBeforeYearLabelMatchesOnlyWholeYearTitle(t *testing.T) {
	for _, tc := range []struct{ title, label string }{{"Before 2026", "Before 2026"}, {"Before 1999", "Before 1999"}, {"Before you deploy, read this", "June"}, {"Before 2026 again", "June"}, {"Before 26", "June"}} {
		d := makeTilePage(2026, "Fixture", []Card{{Kind: "milestone", Month: "2026-06", Title: tc.title}})
		if d.Tiles[0].Label != tc.label {
			t.Fatalf("%q got %q", tc.title, d.Tiles[0].Label)
		}
	}
}
func TestLongPageTitleIsRetainedAndCanWrap(t *testing.T) {
	title := strings.Repeat("longtitle", 160)
	var b bytes.Buffer
	if err := exportTmpl.Execute(&b, makeTilePage(2026, title, nil)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "<h1>"+title+"</h1>") || !strings.Contains(exportTilesCSS, "h1{overflow-wrap:anywhere;min-width:0;") {
		t.Fatal("long page title lost or cannot wrap")
	}
}
