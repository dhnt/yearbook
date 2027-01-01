package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type commit struct {
	repo    string
	when    time.Time
	subject string
}

type tag struct {
	repo, name, subject string
	when                time.Time
}

// Post is one public post, given by the person in posts.json.
type Post struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Date    string `json:"date"` // YYYY-MM-DD
	Summary string `json:"summary"`
}

// git runs a read-only git command with config that could run programs turned off.
func git(dir string, args ...string) ([]byte, error) {
	base := []string{"--no-pager", "--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "log.showSignature=false",
		"-c", "core.pager=cat", "-c", "diff.external=", "-C", dir}
	cmd := exec.Command("git", append(base, args...)...)
	cmd.Env = isolatedGitEnv()
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s in %s: %v: %s", args[0], filepath.Base(dir), err, strings.TrimSpace(errb.String()))
	}
	return out, nil
}

func readRepo(dir string, year int) ([]commit, []tag, []string, error) {
	since := fmt.Sprintf("%d-01-01T00:00:00", year)
	until := fmt.Sprintf("%d-01-01T00:00:00", year+1)
	out, err := git(dir, "log", "--all", "--no-merges", "--since="+since, "--until="+until,
		"--format=%x1e%aI%x1f%an%x1f%ae%x1f%cn%x1f%ce%x1f%s")
	if err != nil {
		return nil, nil, nil, err
	}
	name := filepath.Base(filepath.Clean(dir))
	var cs []commit
	var people []string
	for _, rec := range strings.Split(string(out), "\x1e") {
		f := strings.Split(strings.TrimSpace(rec), "\x1f")
		if len(f) != 6 {
			continue
		}
		t, err := time.Parse(time.RFC3339, f[0])
		if err != nil || t.Year() != year {
			continue
		}
		people = append(people, f[1], f[2], f[3], f[4])
		if i := strings.IndexByte(f[2], '@'); i > 0 {
			people = append(people, f[2][:i])
		}
		cs = append(cs, commit{repo: name, when: t, subject: f[5]})
	}
	out, err = git(dir, "for-each-ref", "refs/tags", "--format=%(refname:short)%1f%(creatordate:iso-strict)%1f%(contents:subject)")
	if err != nil {
		return nil, nil, nil, err
	}
	var ts []tag
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, "\x1f")
		if len(f) != 3 {
			continue
		}
		t, err := time.Parse(time.RFC3339, f[1])
		if err != nil || t.Year() != year {
			continue
		}
		ts = append(ts, tag{repo: name, name: f[0], when: t, subject: f[2]})
	}
	return cs, ts, people, nil
}

var (
	fixRe   = regexp.MustCompile(`(?i)^(fix|bugfix|hotfix|revert|repair)\b|\bfix(es|ed)?\b|\bbug\b|\bbroke\b|\bcrash`)
	featRe  = regexp.MustCompile(`(?i)^(feat|add|ship|launch|release|new|build|introduce|first)\b`)
	choreRe = regexp.MustCompile(`(?i)^(chore|bump|wip|typo|merge|update dependencies|small cleanups?|tidy|tweak|more tests|improve error messages)\b`)
	prefix  = regexp.MustCompile(`^[a-z]+(\([^)]*\))?!?:\s*`)
)

func tidy(subject string) string {
	s := strings.TrimSpace(prefix.ReplaceAllString(subject, ""))
	if s == "" {
		s = strings.TrimSpace(subject)
	}
	if r := []rune(s); len(r) > 90 {
		s = string(r[:89]) + "…"
	}
	return s
}

// Collect reads repositories and posts and proposes cards. Every card starts private.
func Collect(repos []string, postsFile string, year int, title string, extraNames []string) (*State, error) {
	return CollectWords(repos, postsFile, year, title, extraNames, nil)
}

// CollectWords is Collect with the person's private words list: a hit holds the card.
func CollectWords(repos []string, postsFile string, year int, title string, extraNames, words []string) (*State, error) {
	var all []commit
	var tags []tag
	names := append([]string{}, extraNames...)
	for _, r := range repos {
		cs, ts, people, err := readRepo(r, year)
		if err != nil {
			return nil, err
		}
		all = append(all, cs...)
		tags = append(tags, ts...)
		names = append(names, people...)
	}
	var posts []Post
	if postsFile != "" {
		b, err := os.ReadFile(postsFile)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &posts); err != nil {
			return nil, fmt.Errorf("%s: want a JSON list of {title,url,date,summary}: %v", postsFile, err)
		}
	}
	sc := NewScrubber(names)
	sc.Words = cleanWords(words)
	st := &State{Schema: schema, Year: year, Private: sc.Names, Words: sc.Words}
	if title == "" {
		title = fmt.Sprintf("My %d in code", year)
	}
	st.Title = title

	byMonth := map[int][]commit{}
	weeks := make([]int, 53)
	for _, c := range all {
		byMonth[int(c.when.Month())] = append(byMonth[int(c.when.Month())], c)
		w := (c.when.YearDay() - 1) / 7
		if w > 52 {
			w = 52
		}
		weeks[w]++
	}
	for m := 1; m <= 12; m++ {
		cs := byMonth[m]
		if len(cs) == 0 {
			continue
		}
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].when.Before(cs[j].when) })
		projects := map[string]bool{}
		var feats, fixes, rest []string
		seen := map[string]bool{}
		nfix, nchore := 0, 0
		for _, c := range cs {
			projects[c.repo] = true
			line := c.repo + ": " + tidy(c.subject)
			isFix := fixRe.MatchString(c.subject)
			if isFix {
				nfix++
			} else if choreRe.MatchString(tidy(c.subject)) {
				nchore++ // small chores become one line, they would fill the month
				continue
			}
			if seen[strings.ToLower(line)] {
				continue
			}
			seen[strings.ToLower(line)] = true
			switch {
			case isFix:
				fixes = append(fixes, line)
			case featRe.MatchString(c.subject):
				feats = append(feats, line)
			default:
				rest = append(rest, line)
			}
		}
		body := append(feats, rest...)
		if len(body) > 4 {
			body = body[:4]
		}
		if nchore == 1 {
			body = append(body, "1 small chore")
		} else if nchore > 1 {
			body = append(body, fmt.Sprintf("%d small chores", nchore))
		}
		if len(fixes) > 2 {
			fixes = fixes[:2]
		}
		mon := time.Month(m)
		c := Card{ID: fmt.Sprintf("m-%d-%02d", year, m), Kind: "month", Month: fmt.Sprintf("%d-%02d", year, m),
			Title: mon.String(), Body: body, Broke: fixes,
			Stats: Stats{Commits: len(cs), Fixes: nfix, Projects: len(projects)}}
		st.Cards = append(st.Cards, c)
	}
	sort.Slice(tags, func(i, j int) bool { return tags[i].when.Before(tags[j].when) })
	for _, t := range tags {
		c := Card{ID: "t-" + shortHash(t.repo+"\x00"+t.name), Kind: "milestone", Month: t.when.Format("2006-01"),
			Title: t.repo + " " + t.name}
		if s := strings.TrimSpace(t.subject); s != "" && s != t.name {
			c.Body = []string{tidy(s)}
		}
		st.Cards = append(st.Cards, c)
	}
	for _, p := range posts {
		d, err := time.Parse("2006-01-02", p.Date)
		if err != nil || d.Year() != year {
			continue
		}
		h := sha256.Sum256([]byte(p.URL + "\x00" + p.Title))
		c := Card{ID: "p-" + hex.EncodeToString(h[:6]), Kind: "post", Month: d.Format("2006-01"), Title: p.Title, URL: p.URL}
		if s := strings.TrimSpace(p.Summary); s != "" {
			c.Body = []string{s}
		}
		st.Cards = append(st.Cards, c)
	}
	if len(all) > 0 {
		st.Cards = append(st.Cards, Card{ID: "chart", Kind: "chart", Month: fmt.Sprintf("%d-12", year),
			Title: "Busiest weeks", Weeks: weeks, Stats: Stats{Commits: len(all), Projects: len(repos)}})
	}
	for i := range st.Cards {
		scrubCard(sc, &st.Cards[i])
		st.Cards[i].Status = "private"
	}
	sort.SliceStable(st.Cards, func(i, j int) bool { return st.Cards[i].Month < st.Cards[j].Month })
	return st, nil
}

// scrubCard scrubs every public field and sets flags, hold and hash.
func scrubCard(sc *Scrubber, c *Card) {
	c.Flags, c.Hold = nil, false
	do := func(field, v string) string {
		out, fl, hold := sc.Text(field, v)
		c.Flags = append(c.Flags, fl...)
		c.Hold = c.Hold || hold
		return out
	}
	c.Title = do("title", c.Title)
	for i := range c.Body {
		c.Body[i] = do("body", c.Body[i])
	}
	for i := range c.Broke {
		c.Broke[i] = do("broke", c.Broke[i])
	}
	u, fl, hold := sc.URL(c.URL)
	c.URL = u
	c.Flags = append(c.Flags, fl...)
	c.Hold = c.Hold || hold
	// ids and months are built by us, but check them too: a doubt stays private
	if _, fl, hold := sc.Text("id", c.ID); len(fl) > 0 || hold {
		c.ID = "x-" + shortHash(c.ID)
		c.Flags = append(c.Flags, Flag{Field: "id", Kind: "secret", Note: "card id had private text; replaced"})
		c.Hold = true
	}
	if !monthRe.MatchString(c.Month) {
		c.Month = ""
		c.Flags = append(c.Flags, Flag{Field: "month", Kind: "secret", Note: "bad month; kept private"})
		c.Hold = true
	}
	c.Hash = c.computeHash()
}

// cleanWords trims the private list and drops blanks and duplicates.
func cleanWords(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range in {
		w = strings.TrimSpace(w)
		k := strings.ToLower(w)
		if w == "" || strings.HasPrefix(w, "#") || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

var monthRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

func shortHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:6])
}
