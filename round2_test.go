package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Point 1: secrets hidden by encoding, split words, or another language.
func TestEncodedSplitAndForeignSecretsHold(t *testing.T) {
	sc := &Scrubber{}
	cases := map[string][2]string{ // name: {text, what must be gone}
		"percent":         {"fix login, was password%3Dhunter2-test", "hunter2"},
		"base64":          {"note " + base64.StdEncoding.EncodeToString([]byte("Passwort: sommer")), base64.StdEncoding.EncodeToString([]byte("Passwort: sommer"))},
		"hex":             {"note " + hex.EncodeToString([]byte("token=abc")), hex.EncodeToString([]byte("token=abc"))},
		"split keyword":   {"set pass word = hunter2 for now", "hunter2"},
		"split aws key":   {"key AKIA 1234 5678 90AB CDEF", "90AB CDEF"},
		"split random":    {"id Q7f9K2m8 Z4x1V6b3 N5c0R8t2", "Z4x1V6b3"},
		"german":          {"Passwort: Zx9E2EPw1", "Zx9E2EPw1"},
		"spanish":         {"contraseña=Lq83mZp0aa", "Lq83mZp0aa"},
		"lowercase rand":  {"seed q7f9k2m8z4x1v6b3n5c0r8t2 used", "q7f9k2m8z4x1v6b3n5c0r8t2"},
		"hyphen rand":     {"seed q7f9k2m8-z4x1v6b3-n5c0r8t2 used", "z4x1v6b3"},
		"underscore name": {"ok access_token=abcdefgh1234", "abcdefgh1234"},
	}
	for name, c := range cases {
		out, _, hold := sc.Text("body", c[0])
		if !hold || strings.Contains(out, c[1]) {
			t.Errorf("%s: hold=%v out=%q", name, hold, out)
		}
	}
	// plain text stays as it is
	for _, s := range []string{"add dark mode to the settings page", "fix: crash on start in v2.0", "release notes for 2026-12-30", "add-yearly-summary-chart", "Größe: mittel"} {
		if out, flags, hold := sc.Text("body", s); hold || out != s || len(flags) > 0 {
			t.Errorf("plain %q changed: %q %v", s, out, flags)
		}
	}
}

// Point 2: tokens in a link's fragment or path.
func TestURLFragmentAndPathTokens(t *testing.T) {
	sc := &Scrubber{}
	for _, u := range []string{
		"https://example.com/p#access_token=abcdefgh1234",
		"https://example.com/p#k9Xq2mZ7pL4wR8tV",
		"https://example.com/access_token=abcdefgh1234/p",
		"https://example.com/s;jsessionid=x/p",
		"https://example.com/d/Q7f9K2m8Z4x1V6b3N5c0R8t2/view",
	} {
		if got, _, _ := sc.URL(u); got != "" {
			t.Errorf("url %q kept", u)
		}
	}
	if _, _, hold := sc.URL("https://example.com/p#access_token=abcdefgh1234"); !hold {
		t.Error("token in a fragment must hold the card")
	}
	for _, u := range []string{"https://example.com/blog/offline-maps", "https://example.com/blog/post#part-2"} {
		if got, _, _ := sc.URL(u); got != u {
			t.Errorf("plain link %q dropped", u)
		}
	}
}

// Point 3: names without accents, and short name parts.
func TestNamesWithoutAccentsAndShortParts(t *testing.T) {
	sc := &Scrubber{Names: cleanNames([]string{"José García", "Li Wei", "An Lee"})}
	for _, s := range []string{"thanks Jose Garcia for the review", "thanks JOSÉ for the review", "pair with Wei on sync", "asked Li about it", "An said yes", "garcía helped"} {
		out, flags, _ := sc.Text("body", s)
		if !strings.Contains(out, "[name removed]") || len(flags) == 0 {
			t.Errorf("%q: name kept: %q", s, out)
		}
	}
	// word borders, and short parts only with their capitals: half the page must not go
	for _, s := range []string{"add an option", "weight list", "client weird", "a lease plan"} {
		if out, _, _ := sc.Text("body", s); out != s {
			t.Errorf("%q changed: %q", s, out)
		}
	}
}

// reviewServer starts a review page on a state made from fixture f.
func reviewServer(t *testing.T, f fixture, words []string) (base string, rv *reviewer, path string, st *State, dir, posts string) {
	t.Helper()
	root := t.TempDir()
	dir, posts = makeRepo(t, root, f)
	st, err := CollectWords([]string{dir}, posts, 2026, "", nil, words)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(root, "state.json")
	saveState(path, st)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	rv = newReviewer(path, ln.Addr().String())
	go http.Serve(ln, rv)
	return "http://" + ln.Addr().String(), rv, path, st, dir, posts
}

var noFollow = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Point 4: the person's private words hold a card; tickets and secret file names are flagged.
func TestPrivateWordsTicketsAndFileNames(t *testing.T) {
	f := clean()
	f.feat = "add invoice export for Globex Corporation"
	f.fix = "fix: ACME-4821 crash, moved keys to prod-secrets.env"
	base, _, _, st, _, _ := reviewServer(t, f, []string{"Globex Corporation"})
	m := st.card("m-2026-05")
	raw, _ := json.Marshal(m)
	if !m.Hold || strings.Contains(string(raw), "Globex") {
		t.Fatalf("private word: hold=%v %s", m.Hold, raw)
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
	// the private list survives in the state and the export checks it again
	if len(st.Words) != 1 {
		t.Fatalf("private list not kept: %v", st.Words)
	}
	r, _ := http.Get(base + "/")
	body, _ := io.ReadAll(r.Body)
	if !strings.Contains(string(body), "This check cannot know your customers' names; read the card.") {
		t.Error("no plain sentence above the Approve button")
	}
}

// Point 5: an approval is bound to the card text the page showed.
func TestStaleApprovalRefused(t *testing.T) {
	f := clean()
	base, rv, path, st, dir, posts := reviewServer(t, f, nil)
	shown := st.card("m-2026-05").Hash
	// collect runs again with a new commit: same card id, new text
	when := time.Date(2026, 5, 20, 10, 0, 0, 0, time.UTC)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("new"), 0o644)
	gitT(t, dir, when, f.author, f.email, "add", "a.txt")
	gitT(t, dir, when, f.author, f.email, "commit", "-q", "-m", "add a line nobody saw")
	fresh, _ := Collect([]string{dir}, posts, 2026, "", nil)
	saveState(path, fresh)
	r, _ := noFollow.PostForm(base+"/card", url.Values{"id": {"m-2026-05"}, "status": {"approved"}, "hash": {shown}, "token": {rv.token}})
	if loc := r.Header.Get("Location"); loc != "/?n=changed" {
		t.Errorf("stale approval: %q", loc)
	}
	if st2, _ := loadState(path); st2.card("m-2026-05").Status != "private" {
		t.Fatal("a card was approved with text the person never saw")
	}
	// no hash at all: refused too
	r, _ = noFollow.PostForm(base+"/card", url.Values{"id": {"m-2026-05"}, "status": {"approved"}, "token": {rv.token}})
	if st2, _ := loadState(path); st2.card("m-2026-05").Status != "private" {
		t.Fatal("approved without a shown hash")
	}
}

// Points 7 and 12: no approve on the command line, no /preview.
func TestNoCLIApproveNoPreview(t *testing.T) {
	base, _, path, st, _, _ := reviewServer(t, clean(), nil)
	var out, errb bytes.Buffer
	if rc := run([]string{"approve", "--state", path, "--card", st.Cards[0].ID}, &out, &errb); rc != 2 {
		t.Errorf("approve on the command line: rc %d", rc)
	}
	if st2, _ := loadState(path); st2.Cards[0].Status != "private" {
		t.Fatal("approved from the command line")
	}
	if r, _ := http.Get(base + "/preview"); r.StatusCode != 404 {
		t.Errorf("/preview: %d", r.StatusCode)
	}
}

// The monthly run, without --private-words, keeps the list given before.
func TestPrivateWordsKeptByLaterCollect(t *testing.T) {
	f := clean()
	f.feat = "add invoice export for Globex"
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	words := filepath.Join(root, "words.txt")
	os.WriteFile(words, []byte("# customers\nGlobex\n"), 0o600)
	state := filepath.Join(root, "state.json")
	var out, errb bytes.Buffer
	if rc := run([]string{"collect", "--repo", dir, "--posts", posts, "--year", "2026", "--state", state, "--private-words", words}, &out, &errb); rc != 0 {
		t.Fatal(errb.String())
	}
	if rc := run([]string{"collect", "--repo", dir, "--posts", posts, "--year", "2026", "--state", state}, &out, &errb); rc != 0 {
		t.Fatal(errb.String())
	}
	st, _ := loadState(state)
	if c := st.card("m-2026-05"); !c.Hold || len(st.Words) != 1 {
		t.Fatalf("second collect lost the private list: hold=%v words=%v", c.Hold, st.Words)
	}
}

// Points 10 and 11: your own opening, highlight and line for 2027, written on the review page.
func TestYourWordsPrivateUntilApproved(t *testing.T) {
	base, rv, path, _, dir, posts := reviewServer(t, clean(), nil)
	write := func(kind, text string) string {
		r, err := noFollow.PostForm(base+"/note", url.Values{"kind": {kind}, "text": {text}, "token": {rv.token}})
		if err != nil {
			t.Fatal(err)
		}
		return r.Header.Get("Location")
	}
	if loc := write("intro", "I spent this year on small tools for my own family."); loc != "/?n=wrote" {
		t.Fatalf("intro: %q", loc)
	}
	write("highlight", "The day the budget app balanced to the cent.")
	write("next", "Ship the garden bot to two neighbours.")
	if loc := write("motto", "x"); loc != "/?n=refused" {
		t.Errorf("unknown kind: %q", loc)
	}
	if r, _ := noFollow.PostForm(base+"/note", url.Values{"kind": {"intro"}, "text": {"no token"}}); r.StatusCode != 403 {
		t.Errorf("no token: %d", r.StatusCode)
	}
	st, _ := loadState(path)
	in := st.card("w-intro")
	if in == nil || in.Status != "private" || st.card("w-next") == nil {
		t.Fatalf("your words not saved as private cards: %+v", in)
	}
	if b, _, _ := Export(st); strings.Contains(string(b), "small tools") {
		t.Fatal("your words exported before approval")
	}
	// a secret in your own words holds that card
	write("highlight", "finally rotated "+planted["aws"])
	st, _ = loadState(path)
	if h := st.card("w-highlight"); !h.Hold || strings.Contains(h.Body[0], planted["aws"]) {
		t.Fatalf("secret in highlight: %+v", h)
	}
	write("highlight", "The day the budget app balanced to the cent.")
	// collect again keeps your words; then approve them as shown
	fresh, _ := Collect([]string{dir}, posts, 2026, "", nil)
	st, _ = loadState(path)
	merge(st, fresh)
	for _, id := range []string{"w-intro", "w-highlight", "w-next"} {
		c := fresh.card(id)
		if c == nil {
			t.Fatalf("collect dropped %s", id)
		}
		if err := fresh.setStatus(id, "approved", c.Hash); err != nil {
			t.Fatal(err)
		}
	}
	b, _, _ := Export(fresh)
	html := string(b)
	for _, want := range []string{`I spent this year on small tools`, "The day the budget app balanced to the cent.", "Next year", "Ship the garden bot"} {
		if !strings.Contains(html, want) {
			t.Errorf("export misses %q", want)
		}
	}
}

// Point 11: chores in one line, project dots and a legend, the busiest bar labelled.
func TestBeautyChoresDotsBusiestLabel(t *testing.T) {
	f := clean()
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	when := time.Date(2026, 5, 10, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		os.WriteFile(filepath.Join(dir, "a.txt"), []byte{byte('a' + i)}, 0o644)
		gitT(t, dir, when.Add(time.Duration(i)*time.Hour), f.author, f.email, "add", "a.txt")
		gitT(t, dir, when.Add(time.Duration(i)*time.Hour), f.author, f.email, "commit", "-q", "-m", "tweak layout")
	}
	st, _ := Collect([]string{dir}, posts, 2026, "", nil)
	m := st.card("m-2026-05")
	if strings.Contains(strings.Join(m.Body, "|"), "tweak layout") || !strings.Contains(strings.Join(m.Body, "|"), "5 small chores") {
		t.Errorf("chores not collapsed: %v", m.Body)
	}
	html := approveAllAndExport(t, st)
	for _, want := range []string{`data-tile="`, `tiny-app: `, `class="toplabel"`, `class="mo odd"`} {
		if !strings.Contains(html, want) {
			t.Errorf("export misses %q", want)
		}
	}
	if !strings.Contains(html, "5 small chores") {
		t.Error("export lost the collapsed chores text")
	}
}
