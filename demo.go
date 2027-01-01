package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
)

// demoState is an intentionally small, explicit synthetic fixture. It is not
// the Git-generated sample or the historical exported screenshot fixture.
func demoState(year int) *State {
	st := &State{Schema: schema, Year: year, Title: "A year in code (made-up sample data)", DemoSample: true}
	st.Cards = []Card{
		{ID: fmt.Sprintf("m-%d-01", year), Kind: "month", Month: fmt.Sprintf("%d-01", year), Title: "January", Body: []string{"sample-notes: add a reading list"}, Stats: Stats{Commits: 1, Projects: 1}},
		{ID: fmt.Sprintf("m-%d-02", year), Kind: "month", Month: fmt.Sprintf("%d-02", year), Title: "February", Body: []string{"sample-notes: add an offline view"}, Stats: Stats{Commits: 1, Projects: 1}},
		{ID: fmt.Sprintf("m-%d-03", year), Kind: "month", Month: fmt.Sprintf("%d-03", year), Title: "March", Broke: []string{"planted sample key AKIAIOSFODNN7EXAMPLE"}, Stats: Stats{Commits: 1, Projects: 1}},
	}
	sc := NewScrubber(nil)
	for i := range st.Cards {
		scrubCard(sc, &st.Cards[i])
		st.Cards[i].Status = "private"
	}
	return st
}

func cleanupDemo(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("cannot remove incomplete sample directory %s: %w; remove it after all readers finish", dir, err)
	}
	return nil
}

func prepareDemo(parent string, year int) (string, string, error) {
	return prepareDemoContext(context.Background(), parent, year, nil)
}

func prepareDemoContext(ctx context.Context, parent string, year int, created func(string)) (dir, state string, err error) {
	if err = ctx.Err(); err != nil {
		return "", "", err
	}
	dir, err = os.MkdirTemp(parent, "yearbook-sample-")
	if err != nil {
		return "", "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, cleanupDemo(dir))
		}
	}()
	if created != nil {
		created(dir)
	}
	if err = ctx.Err(); err != nil {
		return dir, "", err
	}
	state = filepath.Join(dir, "state.json")
	if err = saveState(state, demoState(year)); err != nil {
		return dir, "", err
	}
	if err = ctx.Err(); err != nil {
		return dir, "", err
	}
	return dir, state, nil
}

func runDemo(args []string, out, errw io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return runDemoContext(ctx, args, out, errw)
}

func runDemoContext(ctx context.Context, args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("yearbook demo", flag.ContinueOnError)
	fs.SetOutput(errw)
	year := fs.Int("year", 2026, "year for the made-up sample")
	addr := fs.String("addr", "127.0.0.1:0", "local review address; port 0 chooses a free port")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errw, "yearbook demo: no paths or positional arguments are needed; use yearbook demo")
		return 2
	}
	dir, state, err := prepareDemoContext(ctx, "", *year, func(dir string) { fmt.Fprintf(out, "Preparing made-up sample in: %s\n", dir) })
	if err != nil {
		fmt.Fprintf(errw, "yearbook demo: %v\n", err)
		return 1
	}
	started := false
	err = serveReviewContext(ctx, state, *addr, func(url string) {
		started = true
		fmt.Fprintf(out, "Made-up sample: 3 cards, all private. No Git needed.\nSample directory: %s\nReview page: %s\nCtrl-C stops review. No approval or export is automatic.\nThe sample directory is retained; delete it only after review and all other readers have finished.\n", dir, url)
	})
	if !started {
		err = errors.Join(err, cleanupDemo(dir))
	}
	if err != nil {
		fmt.Fprintf(errw, "yearbook demo: %v\n", err)
		return 1
	}
	return 0
}
