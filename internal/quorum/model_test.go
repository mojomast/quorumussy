package quorum

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildDinner() DecisionFile {
	d := NewDecision("Dinner", 0.67)
	_ = d.AddMember("Alex", 1)
	_ = d.AddMember("Blair", 1)
	_ = d.AddMember("Casey", 1)
	_ = d.AddOption("Pizza", "", nil)
	_ = d.AddOption("Thai", "", nil)
	_ = d.AddOption("Sushi", "", nil)
	return d
}

func TestNewDecisionDefaultThreshold(t *testing.T) {
	d := NewDecision("Movie", 2)
	if d.Threshold != 0.67 {
		t.Fatalf("threshold = %v", d.Threshold)
	}
	if d.Name != "Movie" || d.Members == nil || d.Options == nil || d.Ballots == nil {
		t.Fatalf("unexpected decision: %#v", d)
	}
}

func TestAddMemberUpsertsCaseInsensitive(t *testing.T) {
	d := NewDecision("x", .5)
	_ = d.AddMember("Alex", 1)
	_ = d.AddMember("alex", 2)
	if len(d.Members) != 1 {
		t.Fatalf("members len=%d", len(d.Members))
	}
	if d.Members[0].Weight != 2 || d.Members[0].Name != "alex" {
		t.Fatalf("member not updated: %#v", d.Members[0])
	}
}

func TestAddOptionUpsertsTags(t *testing.T) {
	d := NewDecision("x", .5)
	_ = d.AddOption("Pizza", "old", []string{"cheap"})
	_ = d.AddOption("pizza", "new", []string{" family ", ""})
	if len(d.Options) != 1 {
		t.Fatalf("options len=%d", len(d.Options))
	}
	if d.Options[0].Description != "new" || d.Options[0].Tags[0] != "family" {
		t.Fatalf("option not updated: %#v", d.Options[0])
	}
}

func TestRecordVoteCreatesUnknownMemberAndOption(t *testing.T) {
	d := NewDecision("x", .5)
	if err := d.RecordVote("Alex", map[string]int{"Pizza": 12}, nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	if len(d.Members) != 1 || len(d.Options) != 1 {
		t.Fatalf("expected auto creation, got members=%d options=%d", len(d.Members), len(d.Options))
	}
	if d.Ballots[0].Preferences["Pizza"] != 10 {
		t.Fatalf("preference not clamped: %#v", d.Ballots[0].Preferences)
	}
}

func TestRecordVoteReplacesExistingBallot(t *testing.T) {
	d := buildDinner()
	_ = d.RecordVote("Alex", map[string]int{"Pizza": 8}, nil, nil, "first")
	_ = d.RecordVote("Alex", map[string]int{"Thai": 9}, nil, nil, "second")
	if len(d.Ballots) != 1 {
		t.Fatalf("ballots len=%d", len(d.Ballots))
	}
	if _, ok := d.Ballots[0].Preferences["Thai"]; !ok {
		t.Fatalf("vote was not replaced: %#v", d.Ballots[0])
	}
}

func TestQuorumReachedWithWeightedSignals(t *testing.T) {
	d := buildDinner()
	_ = d.RecordVote("Alex", map[string]int{"Thai": 10}, nil, nil, "")
	_ = d.RecordVote("Blair", map[string]int{"Thai": 10}, nil, nil, "")
	_ = d.RecordVote("Casey", map[string]int{"Thai": 1}, nil, nil, "")
	q := d.Quorum()
	if !q.Reached || q.Winner != "Thai" {
		t.Fatalf("expected Thai quorum, got %#v", q)
	}
	if q.Signals[0].Signal != 21 {
		t.Fatalf("signal=%v", q.Signals[0].Signal)
	}
}

func TestQuorumBlockedByVeto(t *testing.T) {
	d := buildDinner()
	_ = d.RecordVote("Alex", map[string]int{"Thai": 10}, nil, nil, "")
	_ = d.RecordVote("Blair", map[string]int{"Thai": 10}, nil, nil, "")
	_ = d.RecordVote("Casey", map[string]int{"Thai": 10}, []string{"Thai"}, nil, "")
	q := d.Quorum()
	if q.Reached {
		t.Fatalf("veto should prevent quorum: %#v", q)
	}
	if q.Signals[0].VetoCount != 1 {
		t.Fatalf("veto count=%d", q.Signals[0].VetoCount)
	}
}

func TestPolarizationDetectedForCloseOpposedCamps(t *testing.T) {
	d := NewDecision("Dinner", .8)
	for _, m := range []string{"A", "B", "C", "D"} {
		_ = d.AddMember(m, 1)
	}
	_ = d.AddOption("Pizza", "", nil)
	_ = d.AddOption("Sushi", "", nil)
	_ = d.RecordVote("A", map[string]int{"Pizza": 10, "Sushi": 1}, []string{"Sushi"}, nil, "")
	_ = d.RecordVote("B", map[string]int{"Pizza": 9, "Sushi": 2}, nil, nil, "")
	_ = d.RecordVote("C", map[string]int{"Pizza": 1, "Sushi": 10}, []string{"Pizza"}, nil, "")
	_ = d.RecordVote("D", map[string]int{"Pizza": 2, "Sushi": 9}, nil, nil, "")
	p := d.Polarization()
	if !p.Detected {
		t.Fatalf("expected polarization: %#v", p)
	}
	if !strings.Contains(p.Message, "Biofilm signal") {
		t.Fatalf("message=%q", p.Message)
	}
}

func TestPolarizationNotDetectedWithSingleLeader(t *testing.T) {
	d := buildDinner()
	_ = d.RecordVote("Alex", map[string]int{"Pizza": 10, "Thai": 1}, nil, nil, "")
	_ = d.RecordVote("Blair", map[string]int{"Pizza": 9, "Thai": 1}, nil, nil, "")
	p := d.Polarization()
	if p.Detected {
		t.Fatalf("unexpected polarization: %#v", p)
	}
}

func TestVetoDiagnosticsSoftImbalance(t *testing.T) {
	d := buildDinner()
	_ = d.RecordVote("Alex", nil, []string{"Pizza", "Sushi"}, nil, "")
	v := d.VetoDiagnostics()
	if len(v.Imbalances) != 1 {
		t.Fatalf("imbalances=%#v", v.Imbalances)
	}
	if strings.Contains(strings.ToLower(v.Imbalances[0]), "cheat") {
		t.Fatalf("wording should be soft: %q", v.Imbalances[0])
	}
}

func TestSuggestPrefersSharedToleranceNoVeto(t *testing.T) {
	d := buildDinner()
	d.Threshold = 0.8
	_ = d.RecordVote("Alex", map[string]int{"Pizza": 9, "Thai": 7}, nil, []string{"Thai"}, "")
	_ = d.RecordVote("Blair", map[string]int{"Sushi": 9, "Thai": 7}, nil, []string{"Thai"}, "")
	_ = d.RecordVote("Casey", map[string]int{"Pizza": 2, "Sushi": 2, "Thai": 7}, []string{"Pizza"}, []string{"Thai"}, "")
	s := d.Suggest()
	if s.Option != "Thai" {
		t.Fatalf("suggestion=%#v", s)
	}
	if !strings.Contains(s.Reason, "shared tolerance") {
		t.Fatalf("reason=%q", s.Reason)
	}
}

func TestSuggestReturnsWinnerWhenQuorumReached(t *testing.T) {
	d := buildDinner()
	_ = d.RecordVote("Alex", map[string]int{"Pizza": 10}, nil, nil, "")
	_ = d.RecordVote("Blair", map[string]int{"Pizza": 10}, nil, nil, "")
	_ = d.RecordVote("Casey", map[string]int{"Pizza": 10}, nil, nil, "")
	s := d.Suggest()
	if s.Option != "Pizza" || !strings.Contains(s.Reason, "already formed") {
		t.Fatalf("suggestion=%#v", s)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	d := buildDinner()
	_ = d.RecordVote("Alex", map[string]int{"Pizza": 8}, nil, nil, "")
	path := filepath.Join(t.TempDir(), "decision.json")
	if err := Save(path, d); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != d.Name || len(loaded.Options) != 3 || len(loaded.Ballots) != 1 {
		t.Fatalf("loaded=%#v", loaded)
	}
}
