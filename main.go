// Command yearbook turns local git history and a list of public posts into a
// year-in-review page. Every card starts private; only approved cards are exported.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const usage = `yearbook: your year in code, card by card, private until you approve.

  yearbook demo                                   start a private three-card demo; no Git needed
  yearbook sample  --out DIR                      made-up repositories and posts.json
  yearbook collect --repo DIR [--repo DIR...] [--posts FILE] [--private-words FILE] [--year YYYY] [--title T] --state FILE
  yearbook review  --state FILE [--addr 127.0.0.1:8426]   approve cards here, one by one
  yearbook private --state FILE --card ID         make an approved card private again
  yearbook status  --state FILE [--json]
  yearbook export  --state FILE --out DIR         approved cards only, one index.html

Every month:  bashy schedule add --name yearbook --cron "0 9 1 * *" -- bashy yearbook collect ... --state FILE
              (collect only; new cards wait for your approval)
`

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(out, usage)
		return 0
	}
	if args[0] == "demo" {
		return runDemo(args[1:], out, errw)
	}
	verb := args[0]
	fs := flag.NewFlagSet("yearbook "+verb, flag.ContinueOnError)
	fs.SetOutput(errw)
	var repos multi
	fs.Var(&repos, "repo", "a git repository to read (read-only); repeat for more")
	state := fs.String("state", "", "the local state file")
	posts := fs.String("posts", "", "JSON list of public posts: [{title,url,date,summary}]")
	wordsFile := fs.String("private-words", "", "your private words, one per line (customers, projects, people): a hit holds the card")
	year := fs.Int("year", time.Now().Year(), "the year")
	title := fs.String("title", "", "page title")
	outDir := fs.String("out", "", "output folder")
	addr := fs.String("addr", "127.0.0.1:8426", "review page address (loopback only)")
	card := fs.String("card", "", "card id")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(errw, "yearbook %s: unexpected argument %q\n", verb, fs.Arg(0))
		return 2
	}
	need := func(v, name string) bool {
		if v == "" {
			fmt.Fprintf(errw, "yearbook %s: --%s is required\n%s", verb, name, usage)
			return false
		}
		return true
	}
	fail := func(err error) int { fmt.Fprintf(errw, "yearbook %s: %v\n", verb, err); return 1 }

	switch verb {
	case "sample":
		if !need(*outDir, "out") {
			return 2
		}
		rs, p, err := Sample(*outDir, *year)
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(out, "Made-up sample data in %s:\n", *outDir)
		var flags []string
		for _, r := range rs {
			flags = append(flags, "--repo "+r)
		}
		fmt.Fprintf(out, "  %d repositories and %s\nNext: yearbook collect %s --posts %s --year %d --state STATE.json\n", len(rs), filepath.Base(p), strings.Join(flags, " "), p, *year)
	case "collect":
		if !need(*state, "state") {
			return 2
		}
		if len(repos) == 0 && *posts == "" {
			fmt.Fprintf(errw, "yearbook collect: give at least one --repo or --posts\n")
			return 2
		}
		var words []string
		if *wordsFile != "" {
			b, err := os.ReadFile(*wordsFile)
			if err != nil {
				return fail(err)
			}
			words = strings.Split(string(b), "\n")
		}
		old, err := loadState(*state)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail(err)
		}
		if *wordsFile == "" && old != nil {
			words = old.Words // the monthly run keeps your private list
		}
		st, err := CollectWords(repos, *posts, *year, *title, nil, words)
		if err != nil {
			return fail(err)
		}
		merge(old, st)
		if err := saveState(*state, st); err != nil {
			return fail(err)
		}
		p, a, f, h := st.counts()
		fmt.Fprintf(out, "%d cards proposed for %d: %d private, %d approved, %d flagged, %d held.\nNothing is public. Next: yearbook review --state %s (waits for your approval)\n", len(st.Cards), *year, p, a, f, h, *state)
	case "review":
		if !need(*state, "state") {
			return 2
		}
		err := serveReview(*state, *addr, func(u string) {
			fmt.Fprintf(out, "Review page: %s  (this computer only; Ctrl-C to stop)\n", u)
		})
		if err != nil {
			return fail(err)
		}
	case "private":
		if !need(*state, "state") || !need(*card, "card") {
			return 2
		}
		st, err := loadState(*state)
		if err != nil {
			return fail(err)
		}
		if err := st.setStatus(*card, "private", ""); err != nil {
			return fail(err)
		}
		if err := saveState(*state, st); err != nil {
			return fail(err)
		}
		fmt.Fprintf(out, "%s: private\n", *card)
	case "status":
		if !need(*state, "state") {
			return 2
		}
		st, err := loadState(*state)
		if err != nil {
			return fail(err)
		}
		if *asJSON {
			type row struct {
				ID, Kind, Month, Title, Status string
				Flags                          int
				Hold                           bool
			}
			var rows []row
			for _, c := range st.Cards {
				rows = append(rows, row{c.ID, c.Kind, c.Month, c.Title, c.Status, len(c.Flags), c.Hold})
			}
			b, _ := json.MarshalIndent(rows, "", "  ")
			fmt.Fprintln(out, string(b))
			return 0
		}
		for _, c := range st.Cards {
			mark := c.Status
			if c.Hold {
				mark = "held"
			} else if len(c.Flags) > 0 {
				mark += ", flagged"
			}
			fmt.Fprintf(out, "%-16s %-9s %-8s %-30.30s %s\n", c.ID, c.Kind, c.Month, c.Title, mark)
		}
	case "export":
		if !need(*state, "state") || !need(*outDir, "out") {
			return 2
		}
		st, err := loadState(*state)
		if err != nil {
			return fail(err)
		}
		b, refused, err := Export(st)
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(*outDir, 0o755); err != nil {
			return fail(err)
		}
		dst := filepath.Join(*outDir, "index.html")
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return fail(err)
		}
		n := 0
		for _, c := range st.Cards {
			if c.Status == "approved" {
				n++
			}
		}
		fmt.Fprintf(out, "Wrote %s with %d approved cards. You decide if and where to publish it.\n", dst, n-len(refused))
		if len(refused) > 0 {
			for _, r := range refused {
				fmt.Fprintf(errw, "left out: %s\n", r)
			}
			return 1
		}
	default:
		fmt.Fprintf(errw, "yearbook: unknown command %q\n%s", verb, usage)
		return 2
	}
	return 0
}
