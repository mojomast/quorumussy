# Quorum

Quorum is a local-first Go CLI for family and small-group decisions. It adapts quorum sensing from microbiology into a friendly decision helper: each vote is an **autoinducer signal**, options accumulate toward a configurable **quorum threshold**, and the tool highlights stuck patterns without blaming anyone.

The project intentionally stores everything in local JSON files. There is no network service, account system, or external API.

## Features

- **Quorum threshold + autoinducer accumulation**: weighted 1-10 preferences accumulate until an option reaches the group threshold.
- **Biofilm / polarization detection**: detects close, clustered camps around leading options and explains it as a stuck-pattern warning.
- **Dealbreaker / veto imbalance diagnostics**: reports constructive participation patterns, avoiding accusatory wording.
- **Stochastic switch suggestions**: recommends a compromise or runner-up when the leading choices are close or vetoed.
- **Family-friendly reports**: plain text output for terminal sharing or copy/paste.

## Install

From this repository:

```bash
go build -o quorum .
./quorum --help
```

Or install with Go:

```bash
go install github.com/mojomast/quorumussy@latest
```

## Commands

```text
quorum init <file> --name "Friday dinner" --threshold 0.67
quorum add-member <file> <name> [--weight 1]
quorum add-option <file> <name> [--desc text] [--tags spicy,cheap]
quorum vote <file> <member> --pref Pizza=8,Sushi=3 [--veto Burgers] [--tolerate Thai] [--note text]
quorum status <file>
quorum diagnose <file>
quorum suggest <file>
quorum demo [file]
```

### Data model

A decision file contains:

- `members`: people and optional signal weights
- `options`: choices with descriptions/tags
- `ballots`: each member's preferences, vetoes, tolerances, and notes
- `threshold`: fraction of maximum weighted signal required for quorum

Preferences are integers from `0` to `10`. Vetoes are treated as dealbreakers for that option when computing quorum.

## Example

Create a dinner decision:

```bash
quorum init dinner.json --name "Friday dinner" --threshold 0.67
quorum add-member dinner.json Alex
quorum add-member dinner.json Blair
quorum add-member dinner.json Casey
quorum add-option dinner.json Pizza --tags cheap,comfort
quorum add-option dinner.json Sushi --tags fresh
quorum add-option dinner.json Thai --tags compromise
```

Record signals:

```bash
quorum vote dinner.json Alex  --pref Pizza=9,Sushi=2,Thai=7 --tolerate Thai
quorum vote dinner.json Blair --pref Pizza=8,Sushi=3,Thai=7 --veto Sushi --tolerate Thai
quorum vote dinner.json Casey --pref Pizza=2,Sushi=9,Thai=7 --tolerate Thai
```

Check the result:

```bash
quorum status dinner.json
quorum diagnose dinner.json
quorum suggest dinner.json
```

Generate a complete demo file:

```bash
quorum demo demo.json
quorum status demo.json
```

## Output language

Quorum deliberately avoids labels such as "cheater". Diagnostics use phrases like **participation pattern** and **veto imbalance** so families can discuss constraints without escalating conflict.

## Development

The logic lives in `internal/quorum`; `main.go` is a thin CLI wrapper.

Run tests:

```bash
export PATH="$HOME/go/bin:$PATH"
go test ./...
```

Build:

```bash
go build -o quorum .
```

## Files

- `main.go` — command parsing and text reports
- `internal/quorum/model.go` — JSON model, quorum math, diagnostics, suggestions
- `internal/quorum/model_test.go` — table-driven unit tests for the core package
- `main_test.go` — CLI parsing and smoke tests
- `.gitignore` — Go build artifacts and the `/quorum` binary
