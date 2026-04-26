package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePrefsTable(t *testing.T) {
	tests := []struct {
		name, in string
		want     int
		wantErr  bool
	}{
		{"empty", "", 0, false},
		{"two", "Pizza=8,Sushi=3", 2, false},
		{"bad", "Pizza", 0, true},
		{"nonnumeric", "Pizza=hot", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePrefs(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v", err)
			}
			if len(got) != tt.want {
				t.Fatalf("len=%d", len(got))
			}
		})
	}
}

func TestRunDemoAndStatus(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.json")
	if err := run([]string{"demo", path}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"status", path}); err != nil {
		t.Fatal(err)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	err := run([]string{"bogus"})
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("err=%v", err)
	}
}
