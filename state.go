package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const schema = "yearbook-1"

// Stats are counts only; no names, no paths.
type Stats struct {
	Commits  int `json:"commits,omitempty"`
	Fixes    int `json:"fixes,omitempty"`
	Projects int `json:"projects,omitempty"`
}

// Card is one proposed piece of the yearbook.
type Card struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"` // month, post, milestone, chart
	Month  string   `json:"month"`
	Title  string   `json:"title"`
	Body   []string `json:"body,omitempty"`
	Broke  []string `json:"broke,omitempty"`
	URL    string   `json:"url,omitempty"`
	Stats  Stats    `json:"stats"`
	Weeks  []int    `json:"weeks,omitempty"`
	Status string   `json:"status"` // private, approved
	Flags  []Flag   `json:"flags,omitempty"`
	Hold   bool     `json:"hold"`
	Hash   string   `json:"hash"`
	// for the page only, never stored: lines split into project dot and text
	BodyL  []lineParts `json:"-"`
	BrokeL []lineParts `json:"-"`
}

// State is the local, never-published working file (mode 0600).
type State struct {
	Schema     string `json:"schema"`
	DemoSample bool   `json:"demo_sample,omitempty"`
	Year       int    `json:"year"`
	Title      string `json:"title"`
	// Private: words the scrubber removes. Never exported.
	Private []string `json:"private_words,omitempty"`
	// Words: the person's private list (customers, projects, people). A hit holds the card. Never exported.
	Words []string `json:"private_list,omitempty"`
	Cards []Card   `json:"cards"`
}

// Public fields only, in a fixed order.
func (c *Card) computeHash() string {
	b, _ := json.Marshal(struct {
		ID, Kind, Month, Title string
		Body, Broke            []string
		URL                    string
		Stats                  Stats
		Weeks                  []int
	}{c.ID, c.Kind, c.Month, c.Title, c.Body, c.Broke, c.URL, c.Stats, c.Weeks})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func loadState(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: not a yearbook state file: %v", path, err)
	}
	if s.Schema != schema {
		return nil, fmt.Errorf("%s: schema %q, want %q", path, s.Schema, schema)
	}
	return &s, nil
}

func saveState(path string, s *State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *State) card(id string) *Card {
	for i := range s.Cards {
		if s.Cards[i].ID == id {
			return &s.Cards[i]
		}
	}
	return nil
}

var errHeld = errors.New("this card is held: the scrubber found a secret or was not sure, so it stays private")

var errChanged = errors.New("the card changed since the page showed it; read it again")

// scrubber rebuilds the scrubber this state was made with.
func (s *State) scrubber() *Scrubber {
	sc := NewScrubber(s.Private)
	sc.Words = s.Words
	return sc
}

// setStatus is the only way a card becomes approved. shown is the hash of the
// card the person saw; an approval for any other text is refused.
func (s *State) setStatus(id, status, shown string) error {
	c := s.card(id)
	if c == nil {
		return fmt.Errorf("no card %q", id)
	}
	switch status {
	case "private":
		c.Status = "private"
	case "approved":
		if c.Hold {
			return errHeld
		}
		if c.Hash != c.computeHash() {
			return fmt.Errorf("card %q changed after it was scrubbed; run collect again", id)
		}
		if shown == "" || shown != c.Hash {
			return errChanged
		}
		c.Status = "approved"
	default:
		return fmt.Errorf("unknown status %q", status)
	}
	return nil
}

// merge keeps an earlier approval only when the card is unchanged.
func merge(old *State, fresh *State) {
	if old == nil {
		return
	}
	prev := map[string]Card{}
	for _, c := range old.Cards {
		prev[c.ID] = c
	}
	for i := range fresh.Cards {
		c := &fresh.Cards[i]
		if p, ok := prev[c.ID]; ok && p.Status == "approved" && p.Hash == c.Hash && !c.Hold {
			c.Status = "approved"
		}
	}
	// your own words are not made by collect: keep them, scrubbed again
	sc := fresh.scrubber()
	for _, p := range old.Cards {
		if !strings.HasPrefix(p.ID, "w-") || fresh.card(p.ID) != nil {
			continue
		}
		c := p
		c.Body = append([]string(nil), p.Body...)
		scrubCard(sc, &c)
		c.Status = "private"
		if p.Status == "approved" && p.Hash == c.Hash && !c.Hold {
			c.Status = "approved"
		}
		fresh.Cards = append(fresh.Cards, c)
	}
}

// wordSlots are the three short texts you write yourself on the review page.
var wordSlots = []struct {
	Kind, Title, Hint string
	Max               int
}{
	{"intro", "Opening", "A few words about your year, in your own voice.", 400},
	{"highlight", "Highlight", "The one moment you want people to remember.", 300},
	{"next", "Next year", "One line for next year.", 140},
}

// writeWords saves one of your own texts as a private card. Empty text removes it.
func (s *State) writeWords(kind, text string) error {
	for _, w := range wordSlots {
		if w.Kind != kind {
			continue
		}
		text = strings.Join(strings.Fields(text), " ")
		if len([]rune(text)) > w.Max {
			return fmt.Errorf("%s: at most %d characters", kind, w.Max)
		}
		id := "w-" + kind
		for i := range s.Cards {
			if s.Cards[i].ID == id {
				s.Cards = append(s.Cards[:i], s.Cards[i+1:]...)
				break
			}
		}
		if text == "" {
			return nil
		}
		month := fmt.Sprintf("%d-01", s.Year)
		if kind == "next" {
			month = fmt.Sprintf("%d-12", s.Year)
		}
		c := Card{ID: id, Kind: kind, Month: month, Title: w.Title, Body: []string{text}}
		scrubCard(s.scrubber(), &c)
		c.Status = "private"
		s.Cards = append(s.Cards, c)
		return nil
	}
	return fmt.Errorf("unknown kind %q", kind)
}

func (s *State) counts() (priv, appr, flagged, held int) {
	for _, c := range s.Cards {
		if c.Status == "approved" {
			appr++
		} else {
			priv++
		}
		if c.Hold {
			held++
		} else if len(c.Flags) > 0 {
			flagged++
		}
	}
	return
}
