package quorum

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
)

const Version = "0.1.0"

// DecisionFile is the local JSON document used by the CLI.
type DecisionFile struct {
	Name            string    `json:"name"`
	CreatedAt       time.Time `json:"created_at"`
	Threshold       float64   `json:"threshold"`
	Members         []Member  `json:"members"`
	Options         []Option  `json:"options"`
	Ballots         []Ballot  `json:"ballots"`
	QuorumAutoClose bool      `json:"quorum_auto_close"`
}

type Member struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

type Option struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

type Ballot struct {
	Member      string         `json:"member"`
	Preferences map[string]int `json:"preferences"`
	Vetoes      []string       `json:"vetoes,omitempty"`
	Tolerance   []string       `json:"tolerance,omitempty"`
	Note        string         `json:"note,omitempty"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type OptionSignal struct {
	Name          string
	Signal        float64
	Possible      float64
	Support       float64
	SupportPct    float64
	VetoCount     int
	VetoedBy      []string
	ToleranceHits int
	Rank          int
}

type QuorumReport struct {
	Threshold        float64
	Reached          bool
	Winner           string
	Signals          []OptionSignal
	TotalWeight      float64
	BallotWeight     float64
	AutoinducerLevel float64
}

type PolarizationReport struct {
	Detected bool
	Message  string
	Camps    []Camp
	Score    float64
}

type Camp struct {
	Option  string
	Members []string
	Signal  float64
}

type VetoReport struct {
	Rows         []VetoRow
	Imbalances   []string
	GroupSummary string
}

type VetoRow struct {
	Member          string
	Vetoes          int
	PositiveSignals int
	Proposals       int
	PatternScore    float64
}

type Suggestion struct {
	Option     string
	Reason     string
	Confidence float64
}

func NewDecision(name string, threshold float64) DecisionFile {
	if threshold <= 0 || threshold > 1 {
		threshold = 0.67
	}
	return DecisionFile{Name: name, CreatedAt: time.Now().UTC(), Threshold: threshold, Members: []Member{}, Options: []Option{}, Ballots: []Ballot{}, QuorumAutoClose: false}
}

func Load(path string) (DecisionFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return DecisionFile{}, err
	}
	var d DecisionFile
	if err := json.Unmarshal(b, &d); err != nil {
		return DecisionFile{}, err
	}
	if d.Threshold == 0 {
		d.Threshold = 0.67
	}
	return d, nil
}

func Save(path string, d DecisionFile) error {
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0644)
}

func (d *DecisionFile) AddMember(name string, weight float64) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("member name is required")
	}
	if weight <= 0 {
		weight = 1
	}
	for i, m := range d.Members {
		if equalName(m.Name, name) {
			d.Members[i].Weight = weight
			d.Members[i].Name = name
			return nil
		}
	}
	d.Members = append(d.Members, Member{Name: name, Weight: weight})
	return nil
}

func (d *DecisionFile) AddOption(name, desc string, tags []string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("option name is required")
	}
	for i, o := range d.Options {
		if equalName(o.Name, name) {
			d.Options[i].Description = desc
			d.Options[i].Tags = cleanTags(tags)
			d.Options[i].Name = name
			return nil
		}
	}
	d.Options = append(d.Options, Option{Name: name, Description: desc, Tags: cleanTags(tags)})
	return nil
}

func (d *DecisionFile) RecordVote(member string, prefs map[string]int, vetoes, tolerance []string, note string) error {
	member = strings.TrimSpace(member)
	if member == "" {
		return errors.New("member name is required")
	}
	if _, ok := d.memberWeight(member); !ok {
		_ = d.AddMember(member, 1)
	}
	if len(prefs) == 0 && len(vetoes) == 0 && len(tolerance) == 0 {
		return errors.New("provide at least one preference, veto, or tolerance")
	}
	cleanPrefs := map[string]int{}
	for opt, val := range prefs {
		opt = strings.TrimSpace(opt)
		if opt == "" {
			continue
		}
		if !d.hasOption(opt) {
			_ = d.AddOption(opt, "", nil)
		}
		if val < 0 {
			val = 0
		}
		if val > 10 {
			val = 10
		}
		cleanPrefs[d.canonicalOption(opt)] = val
	}
	vetoes = d.canonicalList(vetoes, true)
	tolerance = d.canonicalList(tolerance, true)
	b := Ballot{Member: member, Preferences: cleanPrefs, Vetoes: vetoes, Tolerance: tolerance, Note: note, UpdatedAt: time.Now().UTC()}
	for i, old := range d.Ballots {
		if equalName(old.Member, member) {
			d.Ballots[i] = b
			return nil
		}
	}
	d.Ballots = append(d.Ballots, b)
	return nil
}

func (d DecisionFile) Quorum() QuorumReport {
	total := d.totalWeight()
	if total == 0 {
		total = float64(len(d.Members))
		if total == 0 {
			total = 1
		}
	}
	possible := total * 10
	sigs := make([]OptionSignal, 0, len(d.Options))
	for _, o := range d.Options {
		sig := OptionSignal{Name: o.Name, Possible: possible}
		vetoers := map[string]bool{}
		for _, b := range d.Ballots {
			w, _ := d.memberWeight(b.Member)
			if w == 0 {
				w = 1
			}
			if containsName(b.Vetoes, o.Name) {
				sig.VetoCount++
				sig.VetoedBy = append(sig.VetoedBy, b.Member)
				vetoers[b.Member] = true
				continue
			}
			if val, ok := prefFor(b.Preferences, o.Name); ok {
				sig.Signal += float64(val) * w
				if val > 0 {
					sig.Support += w
				}
			}
			if containsName(b.Tolerance, o.Name) {
				sig.ToleranceHits++
			}
		}
		if possible > 0 {
			sig.SupportPct = sig.Signal / possible
		}
		_ = vetoers
		sigs = append(sigs, sig)
	}
	sort.SliceStable(sigs, func(i, j int) bool {
		if sigs[i].Signal == sigs[j].Signal {
			return sigs[i].Name < sigs[j].Name
		}
		return sigs[i].Signal > sigs[j].Signal
	})
	for i := range sigs {
		sigs[i].Rank = i + 1
	}
	report := QuorumReport{Threshold: d.Threshold, Signals: sigs, TotalWeight: total, BallotWeight: d.ballotWeight(), AutoinducerLevel: 0}
	if len(sigs) > 0 {
		report.AutoinducerLevel = sigs[0].SupportPct
		if sigs[0].SupportPct >= d.Threshold && sigs[0].VetoCount == 0 {
			report.Reached = true
			report.Winner = sigs[0].Name
		}
	}
	return report
}

func (d DecisionFile) Polarization() PolarizationReport {
	q := d.Quorum()
	if len(q.Signals) < 2 || len(d.Ballots) < 2 {
		return PolarizationReport{Detected: false, Message: "Not enough signals yet to detect clustering."}
	}
	a, b := q.Signals[0], q.Signals[1]
	campA, campB := []string{}, []string{}
	for _, ballot := range d.Ballots {
		av, _ := prefFor(ballot.Preferences, a.Name)
		bv, _ := prefFor(ballot.Preferences, b.Name)
		if containsName(ballot.Vetoes, a.Name) {
			av = 0
		}
		if containsName(ballot.Vetoes, b.Name) {
			bv = 0
		}
		if av >= bv+3 {
			campA = append(campA, ballot.Member)
		}
		if bv >= av+3 {
			campB = append(campB, ballot.Member)
		}
	}
	closeRace := math.Abs(a.Signal-b.Signal) <= math.Max(5, 0.20*a.Possible)
	mutualVeto := a.VetoCount > 0 && b.VetoCount > 0
	detected := closeRace && len(campA) > 0 && len(campB) > 0 && (mutualVeto || len(campA)+len(campB) >= len(d.Ballots))
	score := 0.0
	if a.Possible > 0 {
		score = 1 - math.Min(1, math.Abs(a.Signal-b.Signal)/a.Possible)
	}
	msg := "Preferences are still fluid; no firm subgroup pattern detected."
	if detected {
		msg = fmt.Sprintf("Biofilm signal: the group appears clustered around %s and %s. Treat this as a stuck-pattern warning, not a blame report.", a.Name, b.Name)
	}
	return PolarizationReport{Detected: detected, Message: msg, Score: score, Camps: []Camp{{Option: a.Name, Members: campA, Signal: a.Signal}, {Option: b.Name, Members: campB, Signal: b.Signal}}}
}

func (d DecisionFile) VetoDiagnostics() VetoReport {
	rows := []VetoRow{}
	imbalances := []string{}
	for _, m := range d.Members {
		row := VetoRow{Member: m.Name}
		for _, b := range d.Ballots {
			if equalName(b.Member, m.Name) {
				row.Vetoes = len(b.Vetoes)
				for _, v := range b.Preferences {
					if v >= 6 {
						row.PositiveSignals++
					}
				}
				row.Proposals = len(b.Tolerance)
				break
			}
		}
		row.PatternScore = float64(row.Vetoes) / math.Max(1, float64(row.PositiveSignals+row.Proposals))
		if row.Vetoes >= 2 && row.PositiveSignals+row.Proposals == 0 {
			imbalances = append(imbalances, fmt.Sprintf("%s has more vetoes than positive signals; invite one acceptable alternative before deciding.", row.Member))
		} else if row.PatternScore >= 1.5 {
			imbalances = append(imbalances, fmt.Sprintf("%s shows a veto imbalance; ask what would make an option workable.", row.Member))
		}
		rows = append(rows, row)
	}
	return VetoReport{Rows: rows, Imbalances: imbalances, GroupSummary: fmt.Sprintf("%d participation pattern(s) may need balancing.", len(imbalances))}
}

func (d DecisionFile) Suggest() Suggestion {
	q := d.Quorum()
	if len(q.Signals) == 0 {
		return Suggestion{Reason: "Add options and votes first."}
	}
	if q.Reached {
		return Suggestion{Option: q.Winner, Confidence: q.AutoinducerLevel, Reason: "Quorum has already formed around this option."}
	}
	best := q.Signals[0]
	for _, s := range q.Signals {
		if s.VetoCount == 0 && (s.ToleranceHits > best.ToleranceHits || (s.ToleranceHits == best.ToleranceHits && s.Signal > best.Signal)) {
			best = s
		}
	}
	if best.VetoCount == 0 && best.ToleranceHits > 0 {
		return Suggestion{Option: best.Name, Confidence: math.Min(0.95, best.SupportPct+float64(best.ToleranceHits)*0.08), Reason: "This option appears inside shared tolerance and avoids current vetoes."}
	}
	if len(q.Signals) >= 2 && math.Abs(q.Signals[0].Signal-q.Signals[1].Signal) <= math.Max(3, 0.15*q.Signals[0].Possible) {
		return Suggestion{Option: q.Signals[1].Name, Confidence: q.Signals[1].SupportPct, Reason: "Stochastic switch: the leading options are close, so trying the runner-up may break deadlock fairly."}
	}
	return Suggestion{Option: best.Name, Confidence: best.SupportPct, Reason: "Highest accumulated autoinducer signal so far."}
}

func (d DecisionFile) totalWeight() float64 {
	sum := 0.0
	for _, m := range d.Members {
		if m.Weight > 0 {
			sum += m.Weight
		}
	}
	return sum
}
func (d DecisionFile) ballotWeight() float64 {
	sum := 0.0
	for _, b := range d.Ballots {
		w, _ := d.memberWeight(b.Member)
		if w == 0 {
			w = 1
		}
		sum += w
	}
	return sum
}
func (d DecisionFile) memberWeight(name string) (float64, bool) {
	for _, m := range d.Members {
		if equalName(m.Name, name) {
			if m.Weight <= 0 {
				return 1, true
			}
			return m.Weight, true
		}
	}
	return 0, false
}
func (d DecisionFile) hasOption(name string) bool {
	for _, o := range d.Options {
		if equalName(o.Name, name) {
			return true
		}
	}
	return false
}
func (d DecisionFile) canonicalOption(name string) string {
	for _, o := range d.Options {
		if equalName(o.Name, name) {
			return o.Name
		}
	}
	return strings.TrimSpace(name)
}
func (d *DecisionFile) canonicalList(vals []string, add bool) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if add && !d.hasOption(v) {
			_ = d.AddOption(v, "", nil)
		}
		c := d.canonicalOption(v)
		k := strings.ToLower(c)
		if !seen[k] {
			out = append(out, c)
			seen[k] = true
		}
	}
	return out
}
func cleanTags(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}
func equalName(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
func containsName(list []string, name string) bool {
	for _, v := range list {
		if equalName(v, name) {
			return true
		}
	}
	return false
}
func prefFor(p map[string]int, name string) (int, bool) {
	for k, v := range p {
		if equalName(k, name) {
			return v, true
		}
	}
	return 0, false
}
