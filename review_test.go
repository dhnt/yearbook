package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Last review: earlier tries repeated, one new try each.

// Must-fix 1, earlier tries.
func TestReview1EarlierTries(t *testing.T) {
	sc := &Scrubber{}
	for _, s := range []string{"my password is Zx9E2EPw1", "Passwort: Zx9E2EPw1"} {
		out, _, hold := sc.Text("body", s)
		if !hold || strings.Contains(out, "Zx9E2EPw1") {
			t.Errorf("%q: hold=%v out=%q", s, hold, out)
		}
	}
}

// Must-fix 1, one new try: other link words (French "est", German "lautet",
// Spanish "es") and a value with a special character, in every field.
func TestReview1NewTry(t *testing.T) {
	const (
		fr = "mot de passe est Xk7pQ2rT9s"
		de = "Passwort lautet Tr0ub4dor&3"
		es = "la contraseña es Lq83mZp0aa"
	)
	sc := &Scrubber{}
	for _, s := range []string{fr, de, es} {
		out, _, hold := sc.Text("body", s)
		if !hold || strings.Contains(out, "Xk7pQ2rT9s") || strings.Contains(out, "Tr0ub4dor&3") || strings.Contains(out, "Lq83mZp0aa") {
			t.Errorf("%q: hold=%v out=%q", s, hold, out)
		}
	}
	f := clean()
	f.feat = fr
	f.tagMsg = de
	f.post.Title = es
	f.post.Summary = fr
	root := t.TempDir()
	dir, posts := makeRepo(t, root, f)
	st, err := Collect([]string{dir}, posts, 2026, de, nil) // de is --title
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(st.Cards)
	for _, v := range []string{"Xk7pQ2rT9s", "Tr0ub4dor&3", "Lq83mZp0aa"} {
		if strings.Contains(string(raw), v) {
			t.Errorf("value %q in a card: %s", v, raw)
		}
		if html := approveAllAndExport(t, st); strings.Contains(html, v) {
			t.Errorf("value %q in the export (title reaches the page)", v)
		}
	}
	held := 0
	for _, c := range st.Cards {
		if c.Hold {
			held++
		}
	}
	if held < 3 { // month (feat), milestone (tag message), post (title or summary)
		t.Errorf("want at least 3 held cards for three fields, got %d", held)
	}
	if err := st.writeWords("intro", es); err != nil {
		t.Fatal(err)
	}
	if c := st.card("w-intro"); !c.Hold || strings.Contains(c.Body[0], "Lq83mZp0aa") {
		t.Errorf("your words: hold=%v body=%q", c.Hold, c.Body[0])
	}
}

// Must-fix 2, earlier tries.
func TestReview2EarlierTries(t *testing.T) {
	sc := &Scrubber{Words: []string{"Globex Corporation", "Project Nightingale"}}
	for _, s := range []string{"for Globex-Corporation", "for GlobexCorporation", "Project/Nightingale"} {
		out, flags, hold := sc.Text("body", s)
		if !hold || strings.Contains(out, "Globex") || strings.Contains(out, "Nightingale") || len(flags) == 0 {
			t.Errorf("%q: hold=%v out=%q %v", s, hold, out, flags)
		}
	}
}

// Must-fix 2, one new try: accents, mixed separators, glued, possessive, capitals.
func TestReview2NewTry(t *testing.T) {
	sc := &Scrubber{Words: []string{"Café Aurora", "Nordwind GmbH"}}
	for _, s := range []string{"thanks Café-Aurora's team", "for nordwindgmbh", "CAFE AURORA", "Nordwind-GmbH/café aurora"} {
		out, flags, hold := sc.Text("body", s)
		l := strings.ToLower(out)
		if !hold || strings.Contains(l, "café") || strings.Contains(l, "cafe") || strings.Contains(l, "nordwind") || len(flags) == 0 {
			t.Errorf("%q: hold=%v out=%q %v", s, hold, out, flags)
		}
	}
	// probes (reported, not red): separators the contract does not name
	sc2 := &Scrubber{Words: []string{"Globex Corporation"}}
	for _, s := range []string{"for globex_corporation", "for Globex  Corporation", "for Globex\nCorporation", "the Globex Corporations team"} {
		out, flags, hold := sc2.Text("body", s)
		t.Logf("probe 2 %q: hold=%v out=%q flags=%d", s, hold, out, len(flags))
	}
}

// Must-fix 3, earlier tries: flagged, never held, text kept.
func TestReview3EarlierTries(t *testing.T) {
	sc := &Scrubber{}
	for _, s := range []string{"acme-4821", "ACME4821", "idrsa", "prod-secrets"} {
		out, flags, hold := sc.Text("body", s)
		if hold || out != s || len(flags) == 0 {
			t.Errorf("%q: hold=%v out=%q %v", s, hold, out, flags)
		}
	}
}

// Must-fix 3, one new try: other glued, bare and underscore forms.
func TestReview3NewTry(t *testing.T) {
	sc := &Scrubber{}
	for _, s := range []string{"ided25519", "prod_secrets", "jira12345", "htpasswd", "svc-secrets.toml"} {
		out, flags, hold := sc.Text("body", s)
		if hold || out != s || len(flags) == 0 {
			t.Errorf("%q: hold=%v out=%q %v", s, hold, out, flags)
		}
	}
	// probes (reported, not red): secret-looking variable names with key or token
	for _, s := range []string{"move GITHUB_TOKEN to the CI secrets", "set API_KEY and DATABASE_URL", "read AWS_ACCESS_KEY_ID from env"} {
		out, flags, hold := sc.Text("body", s)
		t.Logf("probe 3 %q: hold=%v out=%q flags=%v", s, hold, out, flags)
	}
}

// Ordinary text is not held by the wider rules: ten everyday commit messages,
// five English and five German, chosen before the run.
var everyday = []string{
	"Fix off-by-one error in date range picker",
	"Add pagination to the user list",
	"Update README with setup instructions",
	"Set compileSdk34 and targetSdk34",
	"Revert commit 3f786850e387",
	"Tippfehler in der Readme korrigiert",
	"Fehler beim Laden der Konfiguration behoben",
	"Abhängigkeiten aktualisiert",
	"UTF8-Kodierung für den Export korrigiert",
	"Schaltjahr-Prüfung für 2028 hinzugefügt",
}

func TestReviewOrdinaryTextNotHeld(t *testing.T) {
	sc := &Scrubber{}
	for _, s := range everyday {
		in := "tiny-app: " + s
		out, flags, hold := sc.Text("body", in)
		if hold || out != in {
			t.Errorf("everyday %q: hold=%v out=%q flags=%v", s, hold, out, flags)
		}
		if len(flags) > 0 {
			t.Logf("everyday %q flagged only: %v", s, flags)
		}
	}
	// the same through collect: every subject must reach its card whole
	root := t.TempDir()
	f := clean()
	dir := filepath.Join(root, f.repoName)
	os.MkdirAll(dir, 0o755)
	gitT(t, dir, time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC), f.author, f.email, "init", "-q")
	for i, s := range everyday {
		os.WriteFile(filepath.Join(dir, "a.txt"), []byte(s), 0o644)
		when := time.Date(2026, time.Month(i%12+1), 5+i, 10, 0, 0, 0, time.UTC)
		gitT(t, dir, when, f.author, f.email, "add", "a.txt")
		gitT(t, dir, when, f.author, f.email, "commit", "-q", "-m", s)
	}
	posts := filepath.Join(root, "posts.json")
	os.WriteFile(posts, []byte("[]"), 0o644)
	st, err := Collect([]string{dir}, posts, 2026, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, c := range st.Cards {
		if c.Hold {
			t.Errorf("month %s held: %+v", c.Month, c)
		}
		all += strings.Join(c.Body, "|") + "|" + strings.Join(c.Broke, "|") + "|"
	}
	for _, s := range everyday {
		if !strings.Contains(all, s) {
			t.Errorf("everyday %q did not reach a card whole: %s", s, all)
		}
	}
	// probes (reported, not red): other everyday identifiers after a word
	for _, s := range []string{
		"Implement HmacSHA256 signing for webhooks",
		"Use Decimal128 in the money code",
		"Upgrade to Go1.22.1",
		"Update Unity2022 project settings",
		"Bump to Vue3.4.0",
		"Fix test for 2026-12-30T10:00:00Z",
		"Cherry-pick 0123abcd4567",
		"Add SHA256sum helper",
		"Bump version to 2.0.0-rc1",
		"Pin Debian to bookworm-20240912",
		"Fix CVE-2024-12345 in curl",
		"Bump Node to 18.20.4 in CI",
	} {
		in := "tiny-app: " + s
		out, flags, hold := sc.Text("body", in)
		t.Logf("probe ordinary %q: hold=%v out=%q flags=%d", s, hold, out, len(flags))
	}
}

// Two review processes on one state file: the second refuses; after a crash
// the lock stays and the message says how to clear it; Ctrl-C removes it.
func TestReviewSecondReviewAndCrash(t *testing.T) {
	bin := os.Getenv("YEARBOOK_BIN")
	if bin == "" {
		t.Skip("YEARBOOK_BIN not set")
	}
	root := t.TempDir()
	dir, posts := makeRepo(t, root, clean())
	st, err := Collect([]string{dir}, posts, 2026, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "state.json")
	saveState(path, st)
	env := append(os.Environ(), "HOME="+root)
	start := func(state string) *exec.Cmd {
		cmd := exec.Command(bin, "review", "--state", state, "--addr", "127.0.0.1:0")
		cmd.Env = env
		cmd.Dir = root
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	waitLock := func(lock string) {
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(lock); err == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("lock %s never appeared", lock)
	}
	lock := path + ".lock"
	first := start(path)
	waitLock(lock)
	pid, _ := os.ReadFile(lock)
	t.Logf("lock holds pid %q", strings.TrimSpace(string(pid)))

	try := func(what string) {
		cmd := exec.Command(bin, "review", "--state", path, "--addr", "127.0.0.1:0")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		rc := 0
		if ee, ok := err.(*exec.ExitError); ok {
			rc = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: rc=%d out=%q", what, rc, strings.TrimSpace(string(out)))
		if rc != 1 || !strings.Contains(string(out), "already open for review") || !strings.Contains(string(out), lock) || !strings.Contains(string(out), "delete "+lock) {
			t.Errorf("%s: want rc 1 and the lock named with how to clear it", what)
		}
	}
	try("second review while the first runs")

	// crash: SIGKILL leaves the lock
	first.Process.Signal(syscall.SIGKILL)
	first.Wait()
	if _, err := os.Stat(lock); err != nil {
		t.Fatalf("after a crash the lock should still be there: %v", err)
	}
	try("second review after a crash (left lock)")

	// a different state file is fine while the lock is left
	other := filepath.Join(root, "other.json")
	saveState(other, st)
	third := start(other)
	waitLock(other + ".lock")
	third.Process.Signal(syscall.SIGINT)
	if err := third.Wait(); err != nil {
		t.Errorf("Ctrl-C: %v", err)
	}
	if _, err := os.Stat(other + ".lock"); err == nil {
		t.Error("Ctrl-C did not remove the lock")
	}

	// the message's way out: delete the lock, then review starts and Ctrl-C cleans up
	os.Remove(lock)
	fourth := start(path)
	waitLock(lock)
	fourth.Process.Signal(syscall.SIGINT)
	if err := fourth.Wait(); err != nil {
		t.Errorf("Ctrl-C after clearing: %v", err)
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("lock left after Ctrl-C")
	}

	// probe (reported, not red): the same file under another spelling
	fifth := start(path)
	waitLock(lock)
	cmd := exec.Command(bin, "review", "--state", "./state.json", "--addr", "127.0.0.1:0")
	cmd.Env, cmd.Dir = env, root
	out, err := cmd.CombinedOutput()
	t.Logf("probe relative path while absolute is locked: err=%v out=%q", err, strings.TrimSpace(string(out)))
	if err == nil {
		t.Error("two reviews on one state file under two spellings: the second did not refuse")
		cmd.Process.Kill()
		cmd.Wait()
	}
	fifth.Process.Signal(syscall.SIGINT)
	fifth.Wait()
}
