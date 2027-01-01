package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDemoNoGitSameFixture(t *testing.T) {
	a := demoState(2026)
	t.Setenv("PATH", t.TempDir())
	dir, state, err := prepareDemo(t.TempDir(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	b, err := loadState(state)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("fixture changes without Git")
	}
	p, n, _, h := b.counts()
	if p != 3 || n != 0 || h != 1 || !b.DemoSample {
		t.Fatalf("bad fixture %d %d %d", p, n, h)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); !os.IsNotExist(err) {
		t.Fatal("export created")
	}
}

func TestDemoRejectsCallerStateAndPaths(t *testing.T) {
	for _, flag := range []string{"--state", "--repo", "--posts", "--out", "--private-words", "--title"} {
		var out, errw bytes.Buffer
		if got := run([]string{"demo", flag, "caller"}, &out, &errw); got != 2 {
			t.Fatalf("%s exit %d", flag, got)
		}
	}
	var out, errw bytes.Buffer
	if got := run([]string{"demo", "caller"}, &out, &errw); got != 2 {
		t.Fatal(got)
	}
}

func TestDemoProvenanceAndHeldPOST(t *testing.T) {
	_, path, err := prepareDemo(t.TempDir(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := loadState(path)
	rv := newReviewer(path, "127.0.0.1:8426")
	badge := `<span class="pill">sample data</span>`
	w := httptest.NewRecorder()
	rv.page(w, "")
	if !strings.Contains(w.Body.String(), badge) {
		t.Fatal("no badge")
	}
	c := st.Cards[2]
	v := url.Values{"id": {c.ID}, "status": {"approved"}, "hash": {c.Hash}, "token": {rv.token}}
	req := httptest.NewRequest("POST", "http://127.0.0.1:8426/card", strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	rv.ServeHTTP(w, req)
	if w.Code != 303 || w.Header().Get("Location") != "/?n=held" {
		t.Fatalf("held POST %d %s", w.Code, w.Header().Get("Location"))
	}
	st, _ = loadState(path)
	if st.Cards[2].Status != "private" {
		t.Fatal("held approved")
	}
	st.DemoSample = false
	saveState(path, st)
	w = httptest.NewRecorder()
	rv.page(w, "")
	if strings.Contains(w.Body.String(), badge) {
		t.Fatal("matching title labels regular state")
	}
	// A regular collection onto the demo state must lose demo provenance.
	st.DemoSample = true
	saveState(path, st)
	posts := filepath.Join(t.TempDir(), "posts.json")
	os.WriteFile(posts, []byte(`[{"title":"ordinary fixture","url":"https://example.com/post","date":"2026-02-01"}]`), 0600)
	var out, errw bytes.Buffer
	if got := run([]string{"collect", "--posts", posts, "--year", "2026", "--title", st.Title, "--state", path}, &out, &errw); got != 0 {
		t.Fatal(errw.String())
	}
	st, _ = loadState(path)
	if st.DemoSample {
		t.Fatal("regular collect kept demo provenance")
	}
	w = httptest.NewRecorder()
	rv.page(w, "")
	if strings.Contains(w.Body.String(), badge) {
		t.Fatal("regular collect shows badge")
	}
}

func TestDemoInvalidAddressCleans(t *testing.T) {
	parent := t.TempDir()
	t.Setenv("TMPDIR", parent)
	t.Setenv("TMP", parent)
	t.Setenv("TEMP", parent)
	var out, errw bytes.Buffer
	if got := run([]string{"demo", "--addr", "invalid"}, &out, &errw); got != 1 {
		t.Fatal(got)
	}
	paths, _ := filepath.Glob(filepath.Join(parent, "yearbook-sample-*"))
	if len(paths) != 0 {
		t.Fatal("left incomplete sample")
	}
	if !strings.Contains(out.String(), "Preparing made-up sample in:") {
		t.Fatal("unreported workspace")
	}
}

// Run the real setup/serve code in a subprocess. Before-ready writer holds the
// setup boundary deterministically so the parent can deliver an actual signal.
type setupPauseWriter struct{ ctx context.Context }

func (w setupPauseWriter) Write(b []byte) (int, error) {
	n, e := os.Stdout.Write(b)
	if bytes.Contains(b, []byte("Preparing made-up")) {
		<-w.ctx.Done()
	}
	return n, e
}
func TestDemoSignalHelper(t *testing.T) {
	mode := os.Getenv("YEARBOOK_TEST_SIGNAL")
	if mode == "" {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var out io.Writer = os.Stdout
	if mode == "before" {
		out = setupPauseWriter{ctx}
	}
	os.Exit(runDemoContext(ctx, nil, out, os.Stderr))
}
func TestDemoInterruptLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("os.Process.Signal interrupt unavailable on Windows; native console check required")
	}
	for _, mode := range []string{"before", "after"} {
		t.Run(mode, func(t *testing.T) {
			parent := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestDemoSignalHelper$")
			cmd.Env = append(os.Environ(), "YEARBOOK_TEST_SIGNAL="+mode, "TMPDIR="+parent, "TMP="+parent, "TEMP="+parent)
			pipe, _ := cmd.StdoutPipe()
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					cmd.Process.Kill()
					cmd.Wait()
				}
			}()
			reached := make(chan string, 1)
			go func() {
				sc := bufio.NewScanner(pipe)
				var path string
				for sc.Scan() {
					line := sc.Text()
					if strings.HasPrefix(line, "Preparing made-up sample in: ") {
						path = strings.TrimPrefix(line, "Preparing made-up sample in: ")
						if mode == "before" {
							reached <- path
							return
						}
					}
					if mode == "after" && strings.HasPrefix(line, "Review page:") {
						reached <- path
						return
					}
				}
			}()
			var path string
			select {
			case path = <-reached:
			case <-time.After(10 * time.Second):
				t.Fatal("no setup/ready marker")
			}
			if err := cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				if mode == "after" && err != nil {
					t.Fatalf("ready exit %v %s", err, stderr.String())
				}
			case <-time.After(10 * time.Second):
				t.Fatal("interrupt hung")
			}
			_, err := os.Stat(path)
			if mode == "before" && !os.IsNotExist(err) {
				t.Fatal("pre-ready directory retained")
			}
			if mode == "after" {
				if err != nil {
					t.Fatal("ready directory removed")
				}
				st, e := loadState(filepath.Join(path, "state.json"))
				if e != nil || len(st.Cards) != 3 {
					t.Fatal("ready sample unavailable")
				}
			}
		})
	}
}

func TestDemoGitEnvironmentIsolation(t *testing.T) {
	root := t.TempDir()
	caller, posts := makeRepo(t, root, clean())
	// Capture caller repository files before injecting caller routing into Git.
	snapshot := func() map[string]string {
		m := map[string]string{}
		filepath.Walk(caller, func(path string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				b, _ := os.ReadFile(path)
				m[path] = string(b)
			}
			return err
		})
		return m
	}
	before := snapshot()
	indexBytes, err := os.ReadFile(filepath.Join(caller, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	template := filepath.Join(root, "template")
	os.Mkdir(template, 0700)
	os.WriteFile(filepath.Join(template, "CALLER-TEMPLATE"), []byte("do not copy"), 0600)
	config := filepath.Join(root, "global-config")
	os.WriteFile(config, []byte(fmt.Sprintf("[init]\n templateDir = %s\n", filepath.ToSlash(template))), 0600)
	for _, populated := range []bool{false, true} {
		t.Run(fmt.Sprint(populated), func(t *testing.T) {
			external := filepath.Join(t.TempDir(), "caller-index")
			if populated {
				os.WriteFile(external, indexBytes, 0600)
			}
			vars := map[string]string{"GIT_INDEX_FILE": external, "GIT_DIR": filepath.Join(caller, ".git"), "GIT_WORK_TREE": caller, "GIT_COMMON_DIR": filepath.Join(caller, ".git"), "GIT_OBJECT_DIRECTORY": filepath.Join(caller, ".git", "objects"), "GIT_ALTERNATE_OBJECT_DIRECTORIES": filepath.Join(caller, ".git", "objects"), "GIT_CONFIG_GLOBAL": config, "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "core.worktree", "GIT_CONFIG_VALUE_0": caller}
			for k, v := range vars {
				t.Setenv(k, v)
			}
			repos, p, err := Sample(filepath.Join(t.TempDir(), "sample"), 2026)
			if err != nil {
				t.Fatal(err)
			}
			st, err := Collect(repos, p, 2026, "sample", nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(st.Cards) != 21 {
				t.Fatalf("sample cards %d", len(st.Cards))
			}
			for _, r := range repos {
				if _, err := os.Stat(filepath.Join(r, ".git", "CALLER-TEMPLATE")); !os.IsNotExist(err) {
					t.Fatal("caller template imported")
				}
			}
			b, err := os.ReadFile(external)
			if populated {
				if err != nil || !bytes.Equal(b, indexBytes) {
					t.Fatal("caller index changed")
				}
			} else if !os.IsNotExist(err) {
				t.Fatal("external index created")
			}
			if !reflect.DeepEqual(before, snapshot()) {
				t.Fatal("caller repository changed")
			}
			// Explicit ordinary-repository selection still works despite poisoned env.
			own, err := Collect([]string{caller}, posts, 2026, "ordinary", nil)
			if err != nil || len(own.Cards) == 0 {
				t.Fatalf("ordinary selection %v", err)
			}
			if !reflect.DeepEqual(before, snapshot()) {
				t.Fatal("ordinary collect changed caller")
			}
			b, _ = json.Marshal(st)
			if strings.Contains(string(b), clean().feat) {
				t.Fatal("caller history entered synthetic sample")
			}
		})
	}
}
