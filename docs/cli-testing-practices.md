# Go CLI Testing Practices

Principles and patterns for testing Go command-line tools, distilled from
the Cobra enterprise guide, charmbracelet ecosystem (fang, gum, wish,
bubbletea), Google's Go style guide, and the Go team's own `cmd/go` test
infrastructure.

---

## Source Summary

### Cobra Enterprise Guide

Cobra's official guide recommends dependency injection over package globals,
`cmd.ExecuteC()` for integration tests, and `cmd.SetOut(buf)` for output
capture. Commands should use `cmd.Printf()` (not `fmt.Printf()`) so output
is capturable. `RunE` (not `Run`) is required for testable error paths.

### charmbracelet Ecosystem (fang, gum, wish, bubbletea)

Fang uses **golden-file snapshot testing** as its primary strategy: an
`exercise()` helper runs standard scenarios (error, version, help) and
compares output against committed baseline files. Output width is controlled
via `__FANG_TEST_WIDTH` env var for deterministic snapshots. Gum tests via
shell scripts that invoke the compiled binary. Wish mocks SSH sessions via
`testsession.New()`. Bubbletea tests the `Model` interface (Init → Update →
View) as a pure state machine — no process execution needed.

### Google Go Style Guide

Three key rules: (1) no assertion helper libraries — keep validation inline
with `if got != want { t.Errorf(...) }`; (2) use `t.Helper()` on all setup
functions so failures report the caller's line; (3) use `t.Fatal()` in
helpers (environment problems) but `t.Error()` in test logic (code
problems). Table-driven tests should use maps (not slices) to expose
ordering dependencies. `t.Parallel()` should be the default, not the
exception.

### Go Team — testscript

The `go` command itself is tested via `rogpeppe/go-internal/testscript`, a
shell-like DSL where each `.txt` file is a sequence of commands and expected
outputs. This is the gold standard for E2E CLI testing in Go. It handles
binary compilation, temp directories, environment isolation, and output
comparison in a single framework.

---

## Principles

### P1. Test the Command, Not the Framework

Cobra handles flag parsing, help generation, and argument validation. Don't
retest those. Test your `RunE` function's behavior: given these inputs, does
it produce this output and these side effects?

### P2. Dependency Injection Makes Commands Testable

Package-level globals (`var client *api.Client`) create implicit coupling
that makes parallel tests racy and mocking awkward. The ideal: commands
accept dependencies via factory functions. The pragmatic middle ground:
keep globals for production but provide a test-only `initTestDeps()` that
sets them before each test.

> *Source: Cobra Enterprise Guide.* "Construct commands via factory functions
> that accept dependencies, allowing test doubles to be injected."

### P3. Three Tiers of CLI Tests

| Tier | What | Tool | Speed | Fidelity |
|---|---|---|---|---|
| **Unit** | Pure functions (validators, parsers, formatters) | `go test` + table-driven | Fast | Low |
| **Integration** | Cobra commands with mock HTTP | `httptest.NewServer` + `cmd.Execute()` | Medium | Medium |
| **E2E** | Compiled binary with real or fake backend | `testscript` or `exec.Command` | Slow | High |

Aim for 60% unit, 35% integration, 5% E2E by test count. Unit tests carry
most coverage; integration tests catch wiring bugs; E2E tests validate the
user's actual experience.

> *Source: Go community consensus + Google testing pyramid.*

### P4. Use `httptest.NewServer`, Not Round-Tripper Mocks

For any CLI that wraps a REST API, the standard Go pattern is to spin up a
real HTTP server in the test process and point the client at it. This tests
the full HTTP stack (headers, status codes, body parsing) without network
latency or external dependencies.

```go
ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    w.WriteHeader(http.StatusOK)
    json.NewEncoder(w).Encode(map[string]any{"ok": true})
}))
defer ts.Close()
client := api.New(&config.Config{BaseURL: ts.URL, ...})
```

Don't mock `http.RoundTripper` — it's lower-level than you need and couples
tests to transport implementation details.

> *Source: Go standard library documentation, httptest package.*

### P5. Table-Driven Tests Are the Default

Every test with more than one case should be table-driven. Use named
subtests (`t.Run(tt.name, ...)`) so failures identify which case broke.
Include edge cases: empty input, nil, max values, malformed data.

```go
tests := []struct {
    name  string
    input string
    want  int
    err   bool
}{
    {"valid", "42", 42, false},
    {"empty", "", 0, true},
    {"negative", "-1", -1, false},
}
for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        t.Parallel()
        got, err := Parse(tt.input)
        if (err != nil) != tt.err {
            t.Fatalf("error = %v, wantErr %v", err, tt.err)
        }
        if got != tt.want {
            t.Errorf("got %d, want %d", got, tt.want)
        }
    })
}
```

> *Source: Google Go Style Guide, Best Practices section.*

### P6. No Assertion Libraries

Go's `testing` package is sufficient. Don't import `testify`, `gomega`, or
write custom `assertEqual()` helpers. Inline assertions are easier to read,
don't hide control flow, and produce better error messages because the
context is right there.

```go
// Good:
if got != want {
    t.Errorf("GetToken() = %q, want %q", got, want)
}

// Bad:
assert.Equal(t, want, got)  // hides the assertion in a helper
```

> *Source: Google Go Style Guide.* "Assertion helpers are not considered
> idiomatic in Go."

### P7. Golden Files for Complex Output

When the expected output is long (help text, formatted tables, NDJSON
streams), use golden-file testing instead of inline string literals. The
test writes actual output to a file and compares it against a committed
baseline. Run with `-update` to regenerate baselines after intentional
changes.

Libraries: `sebdah/goldie/v2` or `gkampitakis/go-snaps`.

The charmbracelet ecosystem uses this extensively. Fang's `exercise()`
helper compares against golden files for every command's help, version, and
error output.

> *Source: charmbracelet/fang test patterns.*

### P8. `t.Parallel()` Is the Default

Every test and subtest that doesn't share mutable state should call
`t.Parallel()`. This catches data races early and runs the suite faster.
The exception: tests that set package-level variables (like `output.Current`)
must run sequentially or use `t.Cleanup()` to restore state.

> *Source: Google Go Style Guide.*

### P9. Capture Output via `cmd.SetOut()`, Not os.Stdout Redirection

Cobra provides `cmd.SetOut(buf)` and `cmd.SetErr(buf)` for output capture.
Use these instead of redirecting `os.Stdout` with pipes, which is fragile
and breaks under `t.Parallel()`. Commands must use `cmd.Printf()` for this
to work — direct `fmt.Printf()` calls bypass the buffer.

For code that writes to `os.Stdout` directly (like our `output.PrintJSON`),
the alternative is the pipe-redirect pattern:

```go
func captureStdout(fn func()) string {
    r, w, _ := os.Pipe()
    old := os.Stdout
    os.Stdout = w
    fn()
    w.Close()
    os.Stdout = old
    var buf bytes.Buffer
    buf.ReadFrom(r)
    return buf.String()
}
```

This is NOT parallel-safe. Use it only in tests that don't call
`t.Parallel()`.

### P10. Test Errors, Not Just Happy Paths

For every command, test at least:
- Happy path (200 response, valid input)
- Authentication failure (401)
- Input validation failure (invalid IDs, bad types)
- Backend error (500)
- Missing prerequisites (no token file, no recalc file)

Error paths are where agents most need stable behavior (structured error
codes, not panics or unformatted stack traces).

### P11. E2E with testscript for Critical Workflows

For the top-level user journey (login → search → cart → checkout → order),
use `rogpeppe/go-internal/testscript`. Each `.txt` file describes a
scenario in a shell-like DSL:

```
# Search for a product
exec rappi search pan --fields id,name
stdout '"id":'
stdout '"name":'
! stderr .

# Invalid store type is rejected
! exec rappi cart add BAD%TYPE 900428360 123:1
stderr 'invalid_store_type'
```

The Go team uses this for hundreds of `cmd/go` test scenarios. It handles
binary compilation, temp dirs, env isolation, and output assertion in a
single framework.

> *Source: rogpeppe/go-internal/testscript, used by the Go team for cmd/go.*

### P12. Login and Interactive Commands Are Testing Gaps — Accept Them

Interactive flows (WhatsApp OTP, stdin prompts, browser redirects) are not
unit-testable without heavyweight stdin mocking that couples tests to UX
details. Accept these as a documented coverage gap (~2-3%). If the
interactive flow is critical, test the non-interactive parts (token
parsing, API calls) independently and leave the stdin orchestration
untested.

---

## Patterns

### PAT1. The `initTestDeps` pattern for package-global injection

When commands read from package-level variables and refactoring to full DI
is too expensive, provide a test-only setup function:

```go
// cmd/testutil_test.go (test-only file)
func initTestDeps(t *testing.T, handler http.HandlerFunc) {
    t.Helper()
    ts := httptest.NewServer(handler)
    t.Cleanup(ts.Close)
    cfg = &config.Config{BaseURL: ts.URL, TokenFile: writeTestToken(t), ...}
    client = api.New(cfg)
    output.Current = output.JSON
}
```

This is pragmatic, not ideal. The ideal is P2 (factory functions with
injected deps). Migrate toward that over time.

### PAT2. The `execCmd` pattern for cobra command testing

```go
func execCmd(t *testing.T, cmd *cobra.Command, args ...string) (string, error) {
    t.Helper()
    buf := new(bytes.Buffer)
    cmd.SetOut(buf)
    cmd.SetErr(buf)
    cmd.SetArgs(args)
    err := cmd.Execute()
    return buf.String(), err
}
```

Usage:
```go
func TestAuthCmd(t *testing.T) {
    initTestDeps(t, func(w http.ResponseWriter, r *http.Request) {
        json.NewEncoder(w).Encode(map[string]any{"id": 123, "first_name": "Test"})
    })
    out, err := execCmd(t, newAuthCmd())
    if err != nil { t.Fatal(err) }
    // parse out as JSON and assert fields
}
```

### PAT3. The `http.ServeMux` pattern for multi-endpoint commands

When a command hits multiple API endpoints (e.g., checkout calls debt →
address → tip → recalculate → summary), use a mux:

```go
mux := http.NewServeMux()
mux.HandleFunc("/payments-conciliator/user-debts/status", func(w http.ResponseWriter, r *http.Request) {
    json.NewEncoder(w).Encode(map[string]any{"has_debt": false})
})
mux.HandleFunc("/api/ms/shopping-cart/v1/hiper/recalculate", func(w http.ResponseWriter, r *http.Request) {
    w.Write(recalcFixture)
})
initTestDepsWithMux(t, mux)
```

### PAT4. The fixture file pattern for complex API responses

For API responses larger than ~5 lines, store them as JSON files in
`testdata/`:

```
testdata/
  orders_list.json
  order_state_2447100926.json
  order_resume_2447100926.json
```

Load in tests:
```go
func loadFixture(t *testing.T, name string) []byte {
    t.Helper()
    data, err := os.ReadFile(filepath.Join("testdata", name))
    if err != nil { t.Fatal(err) }
    return data
}
```

This keeps test files readable and makes fixture updates a simple file edit.

### PAT5. The `t.Setenv` + `t.TempDir` pattern for config testing

Go 1.17+ provides `t.Setenv()` which automatically restores the env var
after the test. Combined with `t.TempDir()` for file-based config:

```go
func TestGetToken_FromEnv(t *testing.T) {
    t.Setenv("RAPPI_TOKEN", "ft.test_token")
    cfg := &Config{TokenFile: "/nonexistent"}
    got, err := cfg.GetToken()
    if err != nil { t.Fatal(err) }
    if got != "ft.test_token" { t.Errorf("got %q", got) }
}
```

No manual cleanup needed. Parallel-safe (each test gets its own env copy).

---

## Anti-Patterns

### AP1. Testing Cobra's flag parsing

```go
// Don't:
func TestSearchCmd_FlagParsing(t *testing.T) {
    cmd := newSearchCmd()
    cmd.SetArgs([]string{"--restaurant"})
    // Assert that the flag was parsed...
}
```

Cobra already tests this. Test what YOUR RunE does with the parsed flag,
not whether Cobra parsed it correctly.

### AP2. Mocking `http.RoundTripper`

```go
// Don't:
type mockTransport struct { ... }
func (m *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) { ... }
```

Use `httptest.NewServer` instead. It tests the full HTTP stack, is easier
to read, and doesn't couple to transport internals.

### AP3. Shared mutable state across parallel tests

```go
// Don't:
var globalResult string
func TestA(t *testing.T) {
    t.Parallel()
    globalResult = doSomething() // RACE
}
```

Each test should set up its own state via `initTestDeps` or local
variables. Use `t.Cleanup()` to tear down.

### AP4. Testing log output or debug messages

```go
// Don't:
func TestSearchCmd_LogsQuery(t *testing.T) {
    // Assert that a debug log was emitted...
}
```

Log messages are implementation details. Test the observable output (stdout
JSON) and side effects (API calls made), not internal logging.

### AP5. Over-mocking internal functions

```go
// Don't:
var searchFunc = client.Search  // package-level for mocking
func TestSearchCmd(t *testing.T) {
    searchFunc = func(...) { return fakeResult }
}
```

Mock at the HTTP boundary (`httptest.NewServer`), not at internal function
boundaries. This tests more of your code and catches integration bugs that
function-level mocks miss.

---

## Testing Taxonomy for This Project

| Layer | What to test | How | Coverage target |
|---|---|---|---|
| Pure functions | validators, parsers, formatters, math helpers | Table-driven unit tests | 98%+ |
| API client | HTTP request/response handling | `httptest.NewServer` | 95%+ |
| Cobra commands | Full command flow (flags → API → output) | `initTestDeps` + `execCmd` | 90%+ |
| Interactive flows | Login, stdin prompts | Skip (documented gap) | 0% |
| Entry point | `main.go` | E2E only (testscript) | 0% |

**Expected total: 95-98%** with login.go + main.go as the accepted gap.

---

## References

- Cobra Enterprise Guide — cobra.dev/docs/explanations/enterprise-guide/
- Google Go Style Guide — google.github.io/styleguide/go/best-practices.html
- charmbracelet/fang test patterns — github.com/charmbracelet/fang
- charmbracelet/wish test patterns — github.com/charmbracelet/wish
- rogpeppe/go-internal/testscript — github.com/rogpeppe/go-internal
- Go Blog: Integration Test Coverage — go.dev/blog/integration-test-coverage
- httptest package — pkg.go.dev/net/http/httptest
- Gian Arb: Testing Cobra CLI Apps — gianarb.it/blog/golang-mockmania-cli-command-with-cobra
- John Googles: CLI testing with testscript — bitfieldconsulting.com/posts/cli-testing
