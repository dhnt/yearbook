package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Planted secrets, all made up. Each one must never reach the exported page.
var planted = map[string]string{
	"aws":    "AKIAZZZZZZZZZZZZZZZZ",
	"github": "ghp_Zx9Qw8Er7Ty6Ui5Op4As3Df2Gh1Jk0LzXcVb",
	"apikey": "sk-test-Zx9Qw8Er7Ty6Ui5Op4As3",
	"slack":  "xoxb-1234567890-abcdefghij",
	"jwt":    "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTYifQ.c2lnbmF0dXJlLXRlc3Q",
	"random": "Q7f9K2m8Z4x1V6b3N5c0R8t2Y",
	"pass":   "password=hunter2-test",
}

func gitT(t *testing.T, dir string, when time.Time, name, email string, args ...string) {
	t.Helper()
	base := []string{"-c", "user.name=" + name, "-c", "user.email=" + email, "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false",
		"-c", "core.hooksPath=/dev/null", "-c", "init.defaultBranch=main", "-C", dir}
	cmd := exec.Command("git", append(base, args...)...)
	d := when.Format(time.RFC3339)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

type fixture struct {
	repoName, author, email, feat, fix, tagName, tagMsg string
	post                                                Post
}

func clean() fixture {
	return fixture{repoName: "tiny-app", author: "Robin Testwell", email: "robin@example.com",
		feat: "add the first screen", fix: "fix: crash on start", tagName: "v1.0", tagMsg: "First release",
		post: Post{Title: "Hello year", URL: "https://example.com/hello", Date: "2026-05-02", Summary: "A short note."}}
}

func makeRepo(t *testing.T, root string, f fixture) (string, string) {
	t.Helper()
	dir := filepath.Join(root, f.repoName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 5, 3, 10, 0, 0, 0, time.UTC)
	gitT(t, dir, when, f.author, f.email, "init", "-q")
	for i, s := range []string{f.feat, f.fix} {
		os.WriteFile(filepath.Join(dir, "a.txt"), []byte(s), 0o644)
		gitT(t, dir, when.Add(time.Duration(i)*time.Hour), f.author, f.email, "add", "a.txt")
		gitT(t, dir, when.Add(time.Duration(i)*time.Hour), f.author, f.email, "commit", "-q", "-m", s)
	}
	gitT(t, dir, when.Add(3*time.Hour), f.author, f.email, "tag", "-a", f.tagName, "-m", f.tagMsg)
	posts := filepath.Join(root, "posts.json")
	b, _ := json.Marshal([]Post{f.post})
	os.WriteFile(posts, b, 0o644)
	return dir, posts
}

// approveAll approves every card the rules allow and exports.
func approveAllAndExport(t *testing.T, st *State) string {
	t.Helper()
	for _, c := range st.Cards {
		_ = st.setStatus(c.ID, "approved", c.Hash)
	}
	b, _, err := Export(st)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCleanRunAllPrivateThenExport(t *testing.T) {
	root := t.TempDir()
	dir, posts := makeRepo(t, root, clean())
	st, err := Collect([]string{dir}, posts, 2026, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Cards) < 4 {
		t.Fatalf("want month, milestone, post and chart cards, got %d", len(st.Cards))
	}
	for _, c := range st.Cards {
		if c.Status != "private" || c.Hold {
			t.Errorf("card %s: status %q hold %v, want private and not held", c.ID, c.Status, c.Hold)
		}
	}
	if b, _, _ := Export(st); strings.Contains(string(b), "first screen") {
		t.Fatal("export holds a card nobody approved")
	}
	html := approveAllAndExport(t, st)
	for _, want := range []string{"add the first screen", "crash on start", "tiny-app v1.0", "Hello year", "https://example.com/hello", "<svg"} {
		if !strings.Contains(html, want) {
			t.Errorf("export misses %q", want)
		}
	}
	if strings.Contains(html, "Robin") || strings.Contains(html, "robin@") {
		t.Error("author name or e-mail in the export")
	}
}

// A planted secret in every input field: it never reaches the page and its card is held.
func TestPlantedSecretInEveryField(t *testing.T) {
	fields := map[string]func(*fixture, string){
		"commit subject (feat)": func(f *fixture, s string) { f.feat = "add login with " + s },
		"commit subject (fix)":  func(f *fixture, s string) { f.fix = "fix: leaked " + s },
		"repository name":       func(f *fixture, s string) { f.repoName = "app-" + strings.ReplaceAll(s, "/", "") },
		"tag name":              func(f *fixture, s string) { f.tagName = "v1-" + s },
		"tag message":           func(f *fixture, s string) { f.tagMsg = "release " + s },
		"post title":            func(f *fixture, s string) { f.post.Title = "Notes " + s },
		"post url":              func(f *fixture, s string) { f.post.URL = "https://example.com/p?k=" + url.QueryEscape(s) },
		"post summary":          func(f *fixture, s string) { f.post.Summary = "my key is " + s },
	}
	for fname, set := range fields {
		for kind, secret := range planted {
			if fname == "tag name" && strings.ContainsAny(secret, "= ") {
				continue // not a valid tag name
			}
			t.Run(fname+"/"+kind, func(t *testing.T) {
				f := clean()
				set(&f, secret)
				root := t.TempDir()
				dir, posts := makeRepo(t, root, f)
				st, err := Collect([]string{dir}, posts, 2026, "", nil)
				if err != nil {
					t.Fatal(err)
				}
				raw, _ := json.Marshal(st.Cards)
				core := secret
				if i := strings.IndexAny(secret, "=-_"); kind == "pass" && i > 0 {
					core = secret[i+1:]
				}
				if strings.Contains(string(raw), core) {
					t.Fatalf("secret %q still in a card: %s", core, raw)
				}
				held := false
				for _, c := range st.Cards {
					held = held || c.Hold
				}
				if !held {
					t.Errorf("no card held for a secret in %s", fname)
				}
				html := approveAllAndExport(t, st)
				if strings.Contains(html, core) || strings.Contains(html, url.QueryEscape(core)) {
					t.Fatalf("secret in the export")
				}
			})
		}
	}
}

func TestAuthorNameEmailNeverInCards(t *testing.T) {
	f := clean()
	f.author, f.email = "Quentin Zebulon", "qz.private@example.org"
	f.feat = "add notes for Quentin Zebulon, ask qz.private@example.org"
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	st, _ := Collect([]string{dir}, posts, 2026, "", nil)
	html := approveAllAndExport(t, st)
	for _, bad := range []string{"Quentin", "Zebulon", "qz.private"} {
		if strings.Contains(html, bad) {
			t.Errorf("%q in the export", bad)
		}
	}
	if !strings.Contains(html, "[name removed]") {
		t.Error("want the name shown as removed")
	}
}

func TestScrubberKinds(t *testing.T) {
	sc := &Scrubber{Names: cleanNames([]string{"Robin Testwell"}), Computers: []string{"studio-mini"}}
	cases := []struct{ in, kind, gone string }{
		{"moved to /Users/robin/work/app", "home path", "/Users/robin"},
		{"see /home/alex/.config", "home path", "/home/alex"},
		{`saved in C:\Users\alex\Desktop`, "home path", `C:\Users\alex`},
		{"cache in ~/Library/app", "home path", "~/Library"},
		{"mail ops@corp.example", "address", "ops@corp.example"},
		{"server 192.168.1.20:8080 down", "address", "192.168.1.20"},
		{"ran on localhost:3000", "address", "localhost:3000"},
		{"synced from nas.local", "computer", "nas.local"},
		{"built on studio-mini today", "computer", "studio-mini"},
		{"tested on alex-macbook-pro", "computer", "alex-macbook-pro"},
		{"pair with Robin today", "name", "Robin"},
		{"-----BEGIN OPENSSH PRIVATE KEY----- abc", "secret", "PRIVATE KEY"},
		{"https://user:pw@git.example.com/x", "secret", "user:pw"},
		{"commit 3f786850e387550fdab836ed7e6dc881de23001b", "secret", "3f786850e387"},
	}
	for _, c := range cases {
		out, flags, _ := sc.Text("body", c.in)
		if strings.Contains(out, c.gone) {
			t.Errorf("%q: %q not removed: %q", c.in, c.gone, out)
		}
		found := false
		for _, f := range flags {
			found = found || f.Kind == c.kind
		}
		if !found {
			t.Errorf("%q: want a %s flag, got %v", c.in, c.kind, flags)
		}
	}
	if out, flags, hold := sc.Text("body", "add dark mode to the settings page"); len(flags) > 0 || hold || out != "add dark mode to the settings page" {
		t.Errorf("plain text changed: %q %v", out, flags)
	}
	if _, _, hold := sc.Text("body", "hidden\u202etext"); !hold {
		t.Error("hidden characters must hold the card")
	}
	for _, u := range []string{"http://example.com/a", "https://10.0.0.2/a", "https://nas.local/a", "javascript:alert(1)", "https://x:y@example.com/", "https://example.com:8443/a", "https://example.com/a?ref=x"} {
		if got, _, _ := sc.URL(u); got != "" {
			t.Errorf("url %q kept", u)
		}
	}
}

func TestHeldCannotBeApprovedAndChangesDropApproval(t *testing.T) {
	f := clean()
	f.fix = "fix: leaked " + planted["aws"]
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	st, _ := Collect([]string{dir}, posts, 2026, "", nil)
	var held, post string
	for _, c := range st.Cards {
		if c.Hold {
			held = c.ID
		}
		if c.Kind == "post" {
			post = c.ID
		}
	}
	if err := st.setStatus(held, "approved", st.card(held).Hash); err != errHeld {
		t.Fatalf("approve held card: got %v", err)
	}
	if err := st.setStatus(post, "approved", st.card(post).Hash); err != nil {
		t.Fatal(err)
	}
	// same post, new summary: the approval must not carry over
	f.post.Summary = "A changed note."
	b, _ := json.Marshal([]Post{f.post})
	os.WriteFile(posts, b, 0o644)
	fresh, _ := Collect([]string{dir}, posts, 2026, "", nil)
	merge(st, fresh)
	if c := fresh.card(post); c == nil || c.Status != "private" {
		t.Fatalf("changed card kept its approval: %+v", c)
	}
	// unchanged: it stays approved
	again, _ := Collect([]string{dir}, posts, 2026, "", nil)
	fresh.setStatus(post, "approved", fresh.card(post).Hash)
	merge(fresh, again)
	if again.card(post).Status != "approved" {
		t.Fatal("unchanged card lost its approval")
	}
}

func TestExportFailsClosedOnTamperedState(t *testing.T) {
	root := t.TempDir()
	dir, posts := makeRepo(t, root, clean())
	st, _ := Collect([]string{dir}, posts, 2026, "", nil)
	for _, c := range st.Cards {
		st.setStatus(c.ID, "approved", c.Hash)
	}
	// someone edits the state file: a secret goes in, hash updated, hold cleared
	c := &st.Cards[0]
	c.Body = append(c.Body, "token: "+planted["github"])
	c.Hold = false
	c.Hash = c.computeHash()
	// and another card is edited without updating the hash
	st.Cards[1].Title = "edited at " + "/Users/robin/secret"
	b, refused, err := Export(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(refused) < 2 {
		t.Fatalf("want 2 cards refused, got %v", refused)
	}
	if bytes.Contains(b, []byte(planted["github"])) || bytes.Contains(b, []byte("/Users/robin")) {
		t.Fatal("tampered text reached the export")
	}
	statePath := filepath.Join(root, "state.json")
	saveState(statePath, st)
	var out, errb bytes.Buffer
	if rc := run([]string{"export", "--state", statePath, "--out", filepath.Join(root, "site")}, &out, &errb); rc != 1 {
		t.Fatalf("export rc %d, want 1; %s", rc, errb.String())
	}
	if fi, _ := os.Stat(statePath); fi.Mode().Perm() != 0o600 {
		t.Errorf("state mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestExportIsOfflineAndStatic(t *testing.T) {
	root := t.TempDir()
	dir, posts := makeRepo(t, root, clean())
	st, _ := Collect([]string{dir}, posts, 2026, "", nil)
	html := approveAllAndExport(t, st)
	for _, bad := range []string{"<script", "src=", "@import", "url(", "<link"} {
		if strings.Contains(html, bad) {
			t.Errorf("export has %q", bad)
		}
	}
	if !strings.Contains(html, `name="viewport"`) || !strings.Contains(html, "Content-Security-Policy") {
		t.Error("export misses viewport or CSP")
	}
	if !regexp.MustCompile(`(?i)built on <a href="https://github.com/dhnt/bashy"`).MatchString(html) {
		t.Error("bashy not credited")
	}
}

func treeHash(t *testing.T, dir string) string {
	h := sha256.New()
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		fi, _ := d.Info()
		b, _ := os.ReadFile(p)
		io.WriteString(h, p+fi.ModTime().String())
		h.Write(b)
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

func TestCollectIsReadOnly(t *testing.T) {
	root := t.TempDir()
	dir, posts := makeRepo(t, root, clean())
	before := treeHash(t, dir)
	if _, err := Collect([]string{dir}, posts, 2026, "", nil); err != nil {
		t.Fatal(err)
	}
	if treeHash(t, dir) != before {
		t.Fatal("collect changed the repository")
	}
}

func TestReviewPage(t *testing.T) {
	if err := serveReview("x.json", "0.0.0.0:0", nil); err == nil || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("non-loopback address: %v", err)
	}
	f := clean()
	f.feat = "add " + planted["aws"]
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	st, _ := Collect([]string{dir}, posts, 2026, "", nil)
	path := filepath.Join(root, "state.json")
	saveState(path, st)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	rv := newReviewer(path, ln.Addr().String())
	go http.Serve(ln, rv)
	base := "http://" + ln.Addr().String()
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	r, _ := http.Get(base + "/")
	body, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || !strings.Contains(string(body), rv.token) || strings.Contains(string(body), planted["aws"]) {
		t.Fatalf("review page: %d", r.StatusCode)
	}
	// another Host (DNS rebinding) is refused
	req, _ := http.NewRequest("GET", base+"/", nil)
	req.Host = "evil.example:80"
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != 403 {
		t.Errorf("wrong host: %d", r.StatusCode)
	}
	var post, held string
	for _, c := range st.Cards {
		if c.Kind == "post" {
			post = c.ID
		}
		if c.Hold {
			held = c.ID
		}
	}
	// no token: refused
	r, _ = noFollow.PostForm(base+"/card", url.Values{"id": {post}, "status": {"approved"}})
	if r.StatusCode != 403 {
		t.Errorf("no token: %d", r.StatusCode)
	}
	// with token: saved
	r, _ = noFollow.PostForm(base+"/card", url.Values{"id": {post}, "status": {"approved"}, "hash": {st.card(post).Hash}, "token": {rv.token}})
	if r.StatusCode != 303 {
		t.Errorf("approve: %d", r.StatusCode)
	}
	r, _ = noFollow.PostForm(base+"/card", url.Values{"id": {held}, "status": {"approved"}, "hash": {st.card(held).Hash}, "token": {rv.token}})
	if loc := r.Header.Get("Location"); loc != "/?n=held" {
		t.Errorf("held card: %q", loc)
	}
	st2, _ := loadState(path)
	if st2.card(post).Status != "approved" || st2.card(held).Status != "private" {
		t.Fatal("review page did not save the right statuses")
	}
	// GET cannot change anything
	if r, _ := http.Get(base + "/card?id=" + held + "&status=approved&token=" + rv.token); r.StatusCode != 404 {
		t.Errorf("GET /card: %d", r.StatusCode)
	}
	// a notice from the link is never shown as given
	r, _ = http.Get(base + "/?n=" + url.QueryEscape("Your account is locked"))
	body, _ = io.ReadAll(r.Body)
	if strings.Contains(string(body), "account is locked") {
		t.Error("notice text from the link shown")
	}
}

func TestSampleRunsEndToEnd(t *testing.T) {
	root := t.TempDir()
	repos, posts, err := Sample(filepath.Join(root, "s"), 2026)
	if err != nil {
		t.Fatal(err)
	}
	st, err := Collect(repos, posts, 2026, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, a, f, h := st.counts()
	if a != 0 || p != len(st.Cards) || f == 0 || h == 0 {
		t.Fatalf("sample: %d private %d approved %d flagged %d held; want all private, some flagged and held", p, a, f, h)
	}
	html := approveAllAndExport(t, st)
	for _, bad := range []string{"AKIAIOSFODNN7EXAMPLE", "/Users/sam", "build-box.local", "sam@example.com", "sam-macbook-pro", "http://example.com"} {
		if strings.Contains(html, bad) {
			t.Errorf("%q in the sample export", bad)
		}
	}
}
