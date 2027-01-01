package main

import (
	"os"
	"strings"
	"testing"
)

// Point 6: the docs say what the token is, and for whom the tool is made.
func TestTokenWording(t *testing.T) {
	for _, name := range []string{"README.md", "CONTRACT.md"} {
		b, _ := os.ReadFile(name)
		s := string(b)
		if strings.Contains(s, "one-time token") || !strings.Contains(s, "one user") {
			t.Errorf("%s: token wording wrong (one-time, or no one-user note)", name)
		}
	}
}

// README commands match the contract and name the intended repository explicitly.
func TestReadmeCommands(t *testing.T) {
	readme, _ := os.ReadFile("README.md")
	contract, _ := os.ReadFile("CONTRACT.md")
	skill, _ := os.ReadFile("yearbook.bsh")
	if strings.Contains(string(readme), "<this repository>") || strings.Contains(string(readme), "REPOSITORY-ADDRESS") || !strings.Contains(string(readme), "git clone https://github.com/dhnt/yearbook yearbook") {
		t.Error("README: want the intended yearbook clone URL, without a placeholder")
	}
	sched := `bashy schedule add --name yearbook --cron "0 9 1 * *" -- bashy yearbook collect`
	for name, b := range map[string]string{"README.md": string(readme), "CONTRACT.md": string(contract), "yearbook.bsh": string(skill), "usage": usage} {
		if !strings.Contains(b, sched) {
			t.Errorf("%s: schedule line differs from %q", name, sched)
		}
	}
	for _, verb := range []string{"sample", "collect", "review", "export", "status", "private"} {
		if !strings.Contains(string(readme), "yearbook "+verb) {
			t.Errorf("README: no %q command", verb)
		}
	}
}
