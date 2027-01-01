package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// Must-fix 1: a keyword and a random value with no ":" or "=" between them,
// only a space (and maybe "is"), in any language.
func TestSpaceSeparatedSecretValueHolds(t *testing.T) {
	sc := &Scrubber{}
	for _, s := range []string{
		"my password is Zx9E2EPw1",
		"password Zx9E2EPw1",
		"Passwort ist Zx9E2EPw1",
	} {
		out, _, hold := sc.Text("body", s)
		if !hold || strings.Contains(out, "Zx9E2EPw1") {
			t.Errorf("%q: hold=%v out=%q", s, hold, out)
		}
	}
	for _, s := range []string{"add dark mode to the settings page", "release notes for 2026-12-30"} {
		if out, flags, hold := sc.Text("body", s); hold || out != s || len(flags) > 0 {
			t.Errorf("plain %q changed: %q %v", s, out, flags)
		}
	}
	// the same value, unprotected by "=" or ":", also holds a commit subject,
	// a tag message, a post title/summary, "your words", and --title.
	f := clean()
	f.feat = "my password is Zx9E2EPw1"
	f.tagMsg = "password is Zx9E2EPw1"
	f.post.Title = "note: password is Zx9E2EPw1"
	f.post.Summary = "password is Zx9E2EPw1"
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	st, err := Collect([]string{dir}, posts, 2026, "my password is Zx9E2EPw1", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(st.Cards)
	if strings.Contains(string(raw), "Zx9E2EPw1") {
		t.Fatalf("secret in a card: %s", raw)
	}
	held := false
	for _, c := range st.Cards {
		held = held || c.Hold
	}
	if !held {
		t.Error("no card held for a space-separated secret")
	}
	// --title reaches the page through Export, scrubbed the same way
	html := approveAllAndExport(t, st)
	if strings.Contains(html, "Zx9E2EPw1") {
		t.Fatal("--title leaked into the export")
	}
	if err := st.writeWords("intro", "my password is Zx9E2EPw1"); err != nil {
		t.Fatal(err)
	}
	if c := st.card("w-intro"); !c.Hold || strings.Contains(c.Body[0], "Zx9E2EPw1") {
		t.Fatalf("your words: hold=%v %+v", c.Hold, c)
	}
}

// Must-fix 2: a listed private phrase must hold no matter the separator
// between its words, or none at all.
func TestPrivatePhraseAcrossSeparators(t *testing.T) {
	f := clean()
	f.feat = "add invoice export for Globex-Corporation"
	f.fix = "fix: crash for GlobexCorporation and Project/Nightingale"
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	st, err := CollectWords([]string{dir}, posts, 2026, "", nil, []string{"Globex Corporation", "Project Nightingale"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(st.Cards)
	for _, bad := range []string{"Globex", "Nightingale"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("private phrase %q still in a card: %s", bad, raw)
		}
	}
	held := false
	for _, c := range st.Cards {
		held = held || c.Hold
	}
	if !held {
		t.Error("no card held for a private phrase across separators")
	}
}

// Must-fix 3: the "check" patterns must flag these without needing capitals,
// a dash, an underscore, or a file extension.
func TestWidenedCheckPatternsFlag(t *testing.T) {
	sc := &Scrubber{}
	cases := map[string]string{
		"acme-4821":    "looks like a ticket number; check it",
		"ACME4821":     "looks like a ticket number; check it",
		"idrsa":        "looks like a secret file name; check it",
		"prod-secrets": "looks like a secret file name; check it",
	}
	for text, want := range cases {
		_, flags, hold := sc.Text("body", text)
		found := false
		for _, fl := range flags {
			found = found || fl.Note == want
		}
		if !found || hold {
			t.Errorf("%q: want flag %q, hold=%v, got %v", text, want, hold, flags)
		}
	}
}

// End to end: the three must-fix cases together, through collect and export.
func TestMustFixThreeEndToEnd(t *testing.T) {
	f := clean()
	f.feat = "my password is Zx9E2EPw1, ticket acme-4821"
	f.fix = "fix: moved keys to prod-secrets, thanks Globex-Corporation"
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	st, err := CollectWords([]string{dir}, posts, 2026, "", nil, []string{"Globex Corporation"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(st.Cards)
	for _, bad := range []string{"Zx9E2EPw1", "Globex"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("%q leaked: %s", bad, raw)
		}
	}
	m := st.card("m-2026-05")
	if m == nil || !m.Hold {
		t.Fatalf("month card not held: %+v", m)
	}
	kinds := map[string]bool{}
	for _, fl := range m.Flags {
		kinds[fl.Note] = true
	}
	for _, want := range []string{"looks like a ticket number; check it", "looks like a secret file name; check it"} {
		if !kinds[want] {
			t.Errorf("missing flag %q in %v", want, m.Flags)
		}
	}
}

// Point: two review processes on one state file lose each other's
// approvals; the second must refuse and say how to go on.
func TestSecondReviewOnSameStateRefused(t *testing.T) {
	root := t.TempDir()
	dir, posts := makeRepo(t, root, clean())
	st, err := Collect([]string{dir}, posts, 2026, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "state.json")
	if err := saveState(path, st); err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	go serveReview(path, "127.0.0.1:0", func(string) { close(ready) })
	<-ready
	err = serveReview(path, "127.0.0.1:0", nil)
	if err == nil {
		t.Fatal("second review: want an error, got none")
	}
	if !strings.Contains(err.Error(), "already open for review") || !strings.Contains(err.Error(), path) {
		t.Fatalf("second review: %v", err)
	}
	// a second review on a different state file is fine
	other := filepath.Join(root, "other.json")
	saveState(other, st)
	ready2 := make(chan struct{})
	go serveReview(other, "127.0.0.1:0", func(string) { close(ready2) })
	<-ready2
}

// Export has its own responsive, numbered tile layout; review retains its CSS.
func TestCheapBeauty(t *testing.T) {
	root := t.TempDir()
	dir, posts := makeRepo(t, root, clean())
	st, _ := Collect([]string{dir}, posts, 2026, "", nil)
	html := approveAllAndExport(t, st)
	for _, want := range []string{
		`class="wall"`, `data-tile="`,
		`@media(max-width:540px)`,
		`@media(prefers-color-scheme:dark)`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("export misses %q", want)
		}
	}
}
