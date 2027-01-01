package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
)

type reviewer struct {
	mu    sync.Mutex
	path  string
	token string
	host  string // the only accepted Host header
}

func newReviewer(path, hostport string) *reviewer {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return &reviewer{path: path, token: hex.EncodeToString(b), host: hostport}
}

func (rv *reviewer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	if r.Host != rv.host {
		http.Error(w, "wrong host", http.StatusForbidden)
		return
	}
	rv.mu.Lock()
	defer rv.mu.Unlock()
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/":
		rv.page(w, r.URL.Query().Get("n"))
	case r.Method == http.MethodPost && r.URL.Path == "/note":
		if !rv.allowed(w, r) {
			return
		}
		st, err := loadState(rv.path)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		note := "wrote"
		if err := st.writeWords(r.PostForm.Get("kind"), r.PostForm.Get("text")); err != nil {
			note = "refused"
		} else if err := saveState(rv.path, st); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		http.Redirect(w, r, "/?n="+note, http.StatusSeeOther)
	case r.Method == http.MethodPost && r.URL.Path == "/card":
		if !rv.allowed(w, r) {
			return
		}
		st, err := loadState(rv.path)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		note := "saved"
		if err := st.setStatus(r.PostForm.Get("id"), r.PostForm.Get("status"), r.PostForm.Get("hash")); err != nil {
			note = "refused"
			if err == errHeld {
				note = "held"
			} else if err == errChanged {
				note = "changed"
			}
		} else if err := saveState(rv.path, st); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		http.Redirect(w, r, "/?n="+note, http.StatusSeeOther)
	default:
		http.NotFound(w, r)
	}
}

// allowed checks the Origin and the page token of a POST.
func (rv *reviewer) allowed(w http.ResponseWriter, r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+rv.host {
		http.Error(w, "wrong origin", http.StatusForbidden)
		return false
	}
	if err := r.ParseForm(); err != nil || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("token")), []byte(rv.token)) != 1 {
		http.Error(w, "missing or wrong page token; reload the page", http.StatusForbidden)
		return false
	}
	return true
}

func (rv *reviewer) page(w http.ResponseWriter, notice string) {
	st, err := loadState(rv.path)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	d := build(st.Year, st.Title, nil)
	d.DemoSample = st.DemoSample
	by := map[string][]Card{}
	var months []string
	var check []Card
	for _, w := range wordSlots {
		slot := wordSlot{Kind: w.Kind, Title: w.Title, Hint: w.Hint, Max: w.Max}
		if c := st.card("w-" + w.Kind); c != nil {
			slot.Card = c
			if len(c.Body) > 0 {
				slot.Text = strings.Join(c.Body, "\n\n")
			}
		}
		d.Words = append(d.Words, slot)
	}
	d.Projects = projects(st.Cards)
	for _, c := range st.Cards {
		if strings.HasPrefix(c.ID, "w-") {
			continue // shown under "Your words"
		}
		if c.Hold || (len(c.Flags) > 0 && c.Status != "approved") {
			check = append(check, c) // the cards that need a look come first
			continue
		}
		if _, ok := by[c.Month]; !ok {
			months = append(months, c.Month)
		}
		by[c.Month] = append(by[c.Month], c)
	}
	if len(check) > 0 {
		d.Groups = append(d.Groups, group{Month: "check", Name: "Look first", Cards: check})
	}
	for _, m := range months {
		d.Groups = append(d.Groups, group{Month: m, Name: monthName(m), Cards: by[m]})
	}
	for i := range d.Groups {
		decorate(d.Groups[i].Cards, d.Projects)
	}
	p, a, f, hd := st.counts()
	d.Counts = [4]int{p, a, f, hd}
	d.Review, d.Token = true, rv.token
	// only fixed texts, never text from the link
	d.Notice = map[string]string{"saved": "Saved.", "held": "Not approved: this card is held. The scrubber found a secret or was not sure, so it stays private.", "refused": "Not saved: the card is unknown or changed. Run collect again.", "wrote": "Saved. Your words are a private card until you approve them.", "changed": "Not approved: this card changed since the page showed it. Read it again, then approve."}[notice]
	var b bytes.Buffer
	if err := tmpl.ExecuteTemplate(&b, "review", d); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b.Bytes())
}

// lockState refuses a second review of the same state file: both would miss
// each other's approvals, since each keeps its own in-memory state. It
// returns a function that releases the lock.
func lockState(path string) (func(), error) {
	lock := path + ".lock"
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if os.IsExist(err) {
			pid, _ := os.ReadFile(lock)
			return nil, fmt.Errorf("%s is already open for review (pid %s); stop that review first, or delete %s if you are sure none is running", path, strings.TrimSpace(string(pid)), lock)
		}
		return nil, err
	}
	fmt.Fprint(f, os.Getpid())
	f.Close()
	return func() { os.Remove(lock) }, nil
}

// serveReview listens on a loopback address only.
func serveReview(path, addr string, ready func(url string)) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return serveReviewContext(ctx, path, addr, ready)
}

func serveReviewContext(ctx context.Context, path, addr string, ready func(url string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("review listens on 127.0.0.1 only, not %q", host)
	}
	if _, err := loadState(path); err != nil {
		return err
	}
	unlock, err := lockState(path)
	if err != nil {
		return err
	}
	defer unlock()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			ln.Close()
		case <-done:
		}
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	rv := newReviewer(path, ln.Addr().String())
	if ready != nil {
		ready("http://" + ln.Addr().String() + "/")
	}
	err = http.Serve(ln, rv)
	if ctx.Err() != nil {
		return nil
	}
	return err
}
