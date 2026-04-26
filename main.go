package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/mojomast/quorumussy/internal/quorum"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "quorum:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printHelp()
		return nil
	}
	switch args[0] {
	case "init":
		return cmdInit(args[1:])
	case "add-member":
		return cmdAddMember(args[1:])
	case "add-option":
		return cmdAddOption(args[1:])
	case "vote":
		return cmdVote(args[1:])
	case "status":
		return cmdStatus(args[1:])
	case "diagnose":
		return cmdDiagnose(args[1:])
	case "suggest":
		return cmdSuggest(args[1:])
	case "demo":
		return cmdDemo(args[1:])
	default:
		return fmt.Errorf("unknown command %q (try --help)", args[0])
	}
}

func printHelp() {
	fmt.Println(`Quorum — friendly group decisions using quorum-sensing signals

Usage:
  quorum init <file> --name "Friday dinner" --threshold 0.67
  quorum add-member <file> <name> [--weight 1]
  quorum add-option <file> <name> [--desc text] [--tags spicy,cheap]
  quorum vote <file> <member> --pref Pizza=8,Sushi=3 [--veto Burgers] [--tolerate Thai] [--note text]
  quorum status <file>
  quorum diagnose <file>
  quorum suggest <file>
  quorum demo [file]

Commands write to a local JSON file. Veto diagnostics use softened language such as
"participation pattern" and "veto imbalance" to keep the conversation constructive.`)
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	name := fs.String("name", "Family decision", "decision name")
	threshold := fs.Float64("threshold", 0.67, "quorum threshold between 0 and 1")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: quorum init <file> [--name text] [--threshold 0.67]")
	}
	d := quorum.NewDecision(*name, *threshold)
	if err := quorum.Save(fs.Arg(0), d); err != nil {
		return err
	}
	fmt.Printf("Created %s for %q with %.0f%% quorum threshold.\n", fs.Arg(0), d.Name, d.Threshold*100)
	return nil
}

func cmdAddMember(args []string) error {
	fs := flag.NewFlagSet("add-member", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	weight := fs.Float64("weight", 1, "member signal weight")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("usage: quorum add-member <file> <name> [--weight 1]")
	}
	d, err := quorum.Load(fs.Arg(0))
	if err != nil {
		return err
	}
	if err := d.AddMember(fs.Arg(1), *weight); err != nil {
		return err
	}
	if err := quorum.Save(fs.Arg(0), d); err != nil {
		return err
	}
	fmt.Printf("Added member %s (signal weight %.1f).\n", fs.Arg(1), *weight)
	return nil
}

func cmdAddOption(args []string) error {
	fs := flag.NewFlagSet("add-option", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	desc := fs.String("desc", "", "option description")
	tagText := fs.String("tags", "", "comma-separated tags")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("usage: quorum add-option <file> <name> [--desc text] [--tags a,b]")
	}
	d, err := quorum.Load(fs.Arg(0))
	if err != nil {
		return err
	}
	if err := d.AddOption(fs.Arg(1), *desc, splitCSV(*tagText)); err != nil {
		return err
	}
	if err := quorum.Save(fs.Arg(0), d); err != nil {
		return err
	}
	fmt.Printf("Added option %s.\n", fs.Arg(1))
	return nil
}

func cmdVote(args []string) error {
	fs := flag.NewFlagSet("vote", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	prefText := fs.String("pref", "", "comma-separated preferences Option=1..10")
	vetoText := fs.String("veto", "", "comma-separated dealbreakers")
	tolText := fs.String("tolerate", "", "comma-separated acceptable compromises")
	note := fs.String("note", "", "short note")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("usage: quorum vote <file> <member> --pref Pizza=8,Sushi=3 [--veto X] [--tolerate Y]")
	}
	d, err := quorum.Load(fs.Arg(0))
	if err != nil {
		return err
	}
	prefs, err := parsePrefs(*prefText)
	if err != nil {
		return err
	}
	if err := d.RecordVote(fs.Arg(1), prefs, splitCSV(*vetoText), splitCSV(*tolText), *note); err != nil {
		return err
	}
	if err := quorum.Save(fs.Arg(0), d); err != nil {
		return err
	}
	fmt.Printf("Recorded %s's autoinducer signals.\n", fs.Arg(1))
	return nil
}

func cmdStatus(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: quorum status <file>")
	}
	d, err := quorum.Load(args[0])
	if err != nil {
		return err
	}
	printStatus(d)
	return nil
}

func cmdDiagnose(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: quorum diagnose <file>")
	}
	d, err := quorum.Load(args[0])
	if err != nil {
		return err
	}
	printDiagnosis(d)
	return nil
}

func cmdSuggest(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: quorum suggest <file>")
	}
	d, err := quorum.Load(args[0])
	if err != nil {
		return err
	}
	s := d.Suggest()
	if s.Option == "" {
		fmt.Println(s.Reason)
		return nil
	}
	fmt.Printf("Try: %s\nWhy: %s\nConfidence: %.0f%%\n", s.Option, s.Reason, s.Confidence*100)
	return nil
}

func cmdDemo(args []string) error {
	path := "quorum-demo.json"
	if len(args) > 1 {
		return fmt.Errorf("usage: quorum demo [file]")
	}
	if len(args) == 1 {
		path = args[0]
	}
	d := quorum.NewDecision("Friday family dinner", 0.67)
	for _, m := range []string{"Alex", "Blair", "Casey", "Devon"} {
		_ = d.AddMember(m, 1)
	}
	_ = d.AddOption("Pizza", "easy and familiar", []string{"cheap", "comfort"})
	_ = d.AddOption("Sushi", "lighter dinner", []string{"fresh"})
	_ = d.AddOption("Thai", "middle path with noodles and rice", []string{"spicy", "compromise"})
	_ = d.RecordVote("Alex", map[string]int{"Pizza": 9, "Sushi": 2, "Thai": 7}, []string{}, []string{"Thai"}, "wants something easy")
	_ = d.RecordVote("Blair", map[string]int{"Pizza": 8, "Sushi": 3, "Thai": 7}, []string{"Sushi"}, []string{"Thai"}, "not in the mood for raw fish")
	_ = d.RecordVote("Casey", map[string]int{"Pizza": 2, "Sushi": 9, "Thai": 7}, []string{}, []string{"Thai"}, "likes lighter food")
	_ = d.RecordVote("Devon", map[string]int{"Pizza": 3, "Sushi": 8, "Thai": 7}, []string{"Pizza"}, []string{"Thai"}, "pizza feels too heavy")
	if err := quorum.Save(path, d); err != nil {
		return err
	}
	fmt.Printf("Demo saved to %s\n\n", path)
	printStatus(d)
	fmt.Println()
	printDiagnosis(d)
	fmt.Println()
	s := d.Suggest()
	fmt.Printf("Suggestion: %s — %s\n", s.Option, s.Reason)
	return nil
}

func printStatus(d quorum.DecisionFile) {
	q := d.Quorum()
	fmt.Printf("%s\n", d.Name)
	fmt.Printf("Members: %d  Options: %d  Ballots: %d  Threshold: %.0f%%\n", len(d.Members), len(d.Options), len(d.Ballots), q.Threshold*100)
	if q.Reached {
		fmt.Printf("Quorum formed: %s (autoinducer %.0f%%)\n", q.Winner, q.AutoinducerLevel*100)
	} else {
		fmt.Printf("Quorum not yet formed. Leading autoinducer: %.0f%%\n", q.AutoinducerLevel*100)
	}
	fmt.Println("Signals:")
	for _, s := range q.Signals {
		fmt.Printf("  %d. %-16s signal %4.1f/%4.1f (%3.0f%%) vetoes:%d tolerances:%d\n", s.Rank, s.Name, s.Signal, s.Possible, s.SupportPct*100, s.VetoCount, s.ToleranceHits)
	}
}

func printDiagnosis(d quorum.DecisionFile) {
	p := d.Polarization()
	fmt.Println("Biofilm / polarization check:")
	fmt.Printf("  %s\n", p.Message)
	for _, c := range p.Camps {
		if len(c.Members) > 0 {
			sort.Strings(c.Members)
			fmt.Printf("  %s camp: %s\n", c.Option, strings.Join(c.Members, ", "))
		}
	}
	v := d.VetoDiagnostics()
	fmt.Println("Dealbreaker / veto balance:")
	fmt.Printf("  %s\n", v.GroupSummary)
	for _, msg := range v.Imbalances {
		fmt.Printf("  - %s\n", msg)
	}
	if len(v.Imbalances) == 0 {
		fmt.Println("  No strong veto imbalance detected.")
	}
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := []string{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
func parsePrefs(s string) (map[string]int, error) {
	out := map[string]int{}
	if strings.TrimSpace(s) == "" {
		return out, nil
	}
	for _, part := range splitCSV(s) {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("preference %q must look like Option=8", part)
		}
		n, err := strconv.Atoi(strings.TrimSpace(kv[1]))
		if err != nil {
			return nil, fmt.Errorf("preference %q has non-numeric intensity", part)
		}
		out[strings.TrimSpace(kv[0])] = n
	}
	return out, nil
}
