package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Made-up people and projects only. Some subjects carry planted problems
// (a fake key, a home path, a computer name) to show the scrubber at work.
var sampleRepos = map[string][]string{
	"pocket-ledger": {
		"feat: first CSV import for bank statements", "add monthly budget view", "fix: rounding error in totals",
		"refactor category rules", "add dark mode", "fix crash on empty statement", "ship recurring payments",
		"docs: how to export to a spreadsheet", "add tests for currency parsing", "release notes for v1.0",
		"fix: cents lost when amounts had spaces", "add yearly summary chart", "tidy up the settings page",
		"fix: deploy notes showed key AKIAIOSFODNN7EXAMPLE", "fix date parsing for 31 December",
	},
	"trail-notes": {
		"first map of the river trail", "add offline tiles", "fix GPS drift on long hikes", "add elevation profile",
		"new: share a route as a link", "fix: photos lost their order", "speed up start on old phones",
		"add offline cache in /Users/sam/Library/trail-notes", "add a print view for paper maps", "fix wrong distance in miles",
		"fix sync from build-box.local", "add packing list per trip", "launch the winter route guide",
	},
	"garden-bot": {
		"add soil moisture readings", "fix: sensor sleeps forever", "add a weekly watering plan",
		"new frost warning", "fix off-by-one in the planting calendar", "add seed swap notes",
	},
}

var sampleTags = map[string][][2]string{
	"pocket-ledger": {{"v1.0", "First public release"}, {"v1.4", "Recurring payments"}},
	"trail-notes":   {{"v0.9", "Offline maps"}, {"v2.0", "Winter route guide"}},
}

var samplePosts = []Post{
	{Title: "What a budget app taught me about rounding", URL: "https://example.com/blog/rounding", Date: "2026-03-14", Summary: "Cents go missing in surprising places. Three bugs and the fix."},
	{Title: "Offline maps on a 6-year-old phone", URL: "https://example.com/blog/offline-maps", Date: "2026-06-02", Summary: "Small tiles, fewer requests, a faster start."},
	{Title: "Notes from my home lab", URL: "http://example.com/blog/lab", Date: "2026-08-20", Summary: "Wrote this on sam-macbook-pro, mail me at sam@example.com."},
	{Title: "A year of garden sensors", URL: "https://example.com/blog/garden", Date: "2026-11-09", Summary: "Soil, frost and a bot that waters on time."},
}

// Sample writes made-up git repositories and posts.json into dir.
func Sample(dir string, year int) ([]string, string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, "", fmt.Errorf("Git is required for the full sample. Install Git and ensure git is on PATH, then retry; or run yearbook demo for the three-card sample without Git")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	rng := rand.New(rand.NewSource(int64(year)))
	var repos []string
	names := []string{"garden-bot", "pocket-ledger", "trail-notes"}
	for ri, name := range names {
		r := filepath.Join(dir, name)
		if _, err := os.Stat(r); err == nil {
			return nil, "", fmt.Errorf("%s already exists; use an empty folder", r)
		}
		if err := os.MkdirAll(r, 0o755); err != nil {
			return nil, "", err
		}
		if err := sampleGit(r, time.Time{}, "init", "-q", "-b", "main"); err != nil {
			return nil, "", err
		}
		subjects := sampleRepos[name]
		// spread commits over the year, busier in spring and autumn
		n := 40 + 25*ri
		when := time.Date(year, 1, 3, 10, 0, 0, 0, time.UTC)
		next := 0
		for i := 0; i < n; i++ {
			step := 2 + rng.Intn(8)
			m := when.Month()
			if m >= 3 && m <= 5 || m >= 9 && m <= 10 {
				step = 1 + rng.Intn(4)
			}
			if m == 7 || m == 8 {
				step = 6 + rng.Intn(10)
			}
			when = when.Add(time.Duration(step)*24*time.Hour + time.Duration(rng.Intn(600))*time.Minute)
			if when.Year() != year {
				break
			}
			// real subjects spread over the year, small chores between them
			subj := []string{"small cleanups", "update dependencies", "improve error messages", "more tests", "tweak layout"}[rng.Intn(5)]
			if next < len(subjects) && i*len(subjects) >= next*n*9/10 {
				subj = subjects[next]
				next++
			}
			f := filepath.Join(r, "NOTES.md")
			fh, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				return nil, "", err
			}
			fmt.Fprintf(fh, "- %s %s\n", when.Format("2006-01-02"), subj)
			fh.Close()
			if err := sampleGit(r, when, "add", "NOTES.md"); err != nil {
				return nil, "", err
			}
			if err := sampleGit(r, when, "commit", "-q", "-m", subj); err != nil {
				return nil, "", err
			}
		}
		for ti, t := range sampleTags[name] {
			// tag an older commit, dated in the year
			at := time.Date(year, time.Month(4+ti*6), 10+ri, 12, 0, 0, 0, time.UTC)
			rev := fmt.Sprintf("HEAD~%d", (1-ti)*8)
			if err := sampleGit(r, at, "tag", "-a", t[0], "-m", t[1], rev); err != nil {
				return nil, "", err
			}
		}
		repos = append(repos, r)
	}
	posts := filepath.Join(dir, "posts.json")
	b, _ := json.MarshalIndent(samplePosts, "", "  ")
	if err := os.WriteFile(posts, append(b, '\n'), 0o644); err != nil {
		return nil, "", err
	}
	return repos, posts, nil
}

func sampleGit(dir string, when time.Time, args ...string) error {
	base := []string{"-c", "user.name=Sam Sample", "-c", "user.email=sam.sample@example.com", "-c", "commit.gpgsign=false",
		"-c", "tag.gpgsign=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "init.defaultBranch=main", "-C", dir}
	cmd := exec.Command("git", append(base, args...)...)
	cmd.Env = isolatedGitEnv()
	if !when.IsZero() {
		d := when.Format(time.RFC3339)
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return nil
}
