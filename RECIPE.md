# Go Build Recipe

## Step 1: Scaffold
```bash
cp -r ~/builds/templates/go/* ~/builds/<NAME>/
cd ~/builds/<NAME>
# Replace myproject and Quorum sensing for family and group decisions in go.mod, main.go, main_test.go, README.md
```

## Step 2: Core Module
- Create `cmd/<NAME>/main.go` OR keep flat `main.go` for simple tools
- Create `internal/` or `pkg/` packages for logic
- Use stdlib `flag` for CLI parsing (or `cobra` if spec requires)

## Step 3: Tests
- `go test ./...` runs all tests
- Use table-driven tests
- Aim for 50%+ coverage; at minimum 10 tests
- Use `testing` and `os/exec` for integration tests

## Step 4: Build & Verify
```bash
go mod tidy
go build -o <NAME> .
./<NAME> --help
go test ./...
```

## Step 5: README + .gitignore
- Write README.md with install (`go install`), usage, test commands
- Ensure .gitignore ignores binaries, vendor/

## CRITICAL: Do NOT fall back to Python.
If the spec says Go, you MUST produce a working Go binary.
