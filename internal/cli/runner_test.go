package cli

import (
	"bytes"
	"context"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/engine"
)

// updateGolden regenerates the .expected fixtures from the current
// runner output. Run with `go test -run TestRunnerAcceptance -update`
// when intentional output changes need to be blessed.
var updateGolden = flag.Bool("update", false, "regenerate .expected fixtures under testdata/")

// newRunnerHarness wires a deterministic engine (fixed clock,
// sequential ids) to a Runner writing into an in-memory buffer. The
// returned cleanup function stops the engine and waits for its
// goroutines to drain so tests do not leak goroutines.
func newRunnerHarness(t *testing.T) (*Runner, *bytes.Buffer, *bytes.Buffer, func()) {
	t.Helper()
	accounts := account.NewManager()
	insts := engine.NewInMemoryInstruments()
	clk := engine.NewFixedClock(time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC), time.Second)
	idgen := engine.NewSequentialIDGen("ord", "trade")
	eng := engine.New(accounts, insts,
		engine.WithClock(clk),
		engine.WithIDGen(idgen),
	)

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		_ = eng.Run(ctx)
	}()
	evDone := make(chan struct{})
	go func() {
		defer close(evDone)
		for range eng.Events() {
		}
	}()

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	runner := NewRunner(eng, insts, stdout, stderr, "")

	cleanup := func() {
		cancel()
		<-runDone
		<-evDone
	}
	return runner, stdout, stderr, cleanup
}

// runScript feeds the given multi-line string through the runner and
// returns the combined stdout + stderr output, with stderr lines
// prefixed so failures are obvious in golden diffs.
func runScript(t *testing.T, script string) string {
	t.Helper()
	runner, stdout, stderr, cleanup := newRunnerHarness(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := runner.Run(ctx, strings.NewReader(script)); err != nil {
		t.Fatalf("runner.Run: %v", err)
	}

	// Merge streams deterministically: stdout lines first, then
	// stderr lines. In practice stderr is only populated when a
	// command is explicitly exercising the error path, so test
	// scripts either produce stdout or stderr but rarely both.
	out := stdout.String()
	errOut := stderr.String()
	if errOut != "" {
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += errOut
	}
	return out
}

// TestRunnerAcceptance drives the runner through every .in/.expected
// pair under testdata/. With -update it rewrites the expected files
// from the current runner output, which is the only supported way to
// change them.
func TestRunnerAcceptance(t *testing.T) {
	entries, err := filepath.Glob("testdata/*.in")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("no testdata/*.in fixtures found")
	}
	for _, in := range entries {
		in := in
		name := strings.TrimSuffix(filepath.Base(in), ".in")
		t.Run(name, func(t *testing.T) {
			script, err := os.ReadFile(in)
			if err != nil {
				t.Fatalf("read %s: %v", in, err)
			}
			got := runScript(t, string(script))

			expectedPath := strings.TrimSuffix(in, ".in") + ".expected"
			if *updateGolden {
				if err := os.WriteFile(expectedPath, []byte(got), 0o644); err != nil {
					t.Fatalf("write %s: %v", expectedPath, err)
				}
				return
			}
			want, err := os.ReadFile(expectedPath)
			if err != nil {
				t.Fatalf("read expected %s: %v (run with -update to create)", expectedPath, err)
			}
			if string(want) != got {
				t.Errorf("output mismatch for %s\n--- want ---\n%s\n--- got ---\n%s", name, string(want), got)
			}
		})
	}
}

// TestParse exercises happy-path and error parses so the parser is
// covered independently of runner execution.
func TestParse(t *testing.T) {
	cases := []struct {
		line string
		want CommandKind
		err  bool
	}{
		{"help", CmdHelp, false},
		{"?", CmdHelp, false},
		{"quit", CmdQuit, false},
		{"exit", CmdQuit, false},
		{"register BTCBRL BTC BRL", CmdRegister, false},
		{"credit acc-A BRL 1000", CmdCredit, false},
		{"debit acc-A BRL 1000", CmdDebit, false},
		{"place buy BTCBRL 1.0 100 acc-A", CmdPlace, false},
		{"place sell BTCBRL 1.0 100 acc-A --ioc", CmdPlace, false},
		{"place buy BTCBRL 1.0 100 acc-A --fok", CmdPlace, false},
		{"cancel ord-1", CmdCancel, false},
		{"book BTCBRL", CmdBook, false},
		{"book BTCBRL 5", CmdBook, false},
		{"balance acc-A", CmdBalance, false},
		{"orders acc-A", CmdOrders, false},
		{"trades BTCBRL", CmdTrades, false},
		{"history acc-A", CmdHistory, false},
		{"   ", 0, true}, // empty line → ErrEmptyLine
		{"# comment", 0, true},
		{"bogus", 0, true},
		{"register BTCBRL BTC", 0, true},
		{"place buy BTCBRL", 0, true},
		{"place buy BTCBRL 1 1 acc --xyz", 0, true},
		{"book BTCBRL -1", 0, true},
		{"book BTCBRL abc", 0, true},
	}
	for _, c := range cases {
		c := c
		t.Run(c.line, func(t *testing.T) {
			got, err := Parse(c.line)
			if c.err {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Kind != c.want {
				t.Fatalf("kind = %d, want %d", got.Kind, c.want)
			}
		})
	}
}

// TestExecuteDirect drives the runner.Execute path without going
// through the scanner, verifying help output and quit transition.
func TestExecuteDirect(t *testing.T) {
	runner, _, _, cleanup := newRunnerHarness(t)
	defer cleanup()

	ctx := context.Background()
	out, err := runner.Execute(ctx, Command{Kind: CmdHelp})
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if !strings.Contains(out, "Commands:") {
		t.Fatalf("help output missing header: %q", out)
	}

	out, err = runner.Execute(ctx, Command{Kind: CmdQuit})
	if err != nil {
		t.Fatalf("quit: %v", err)
	}
	if out != "bye" {
		t.Fatalf("quit out = %q", out)
	}
	if !runner.quit {
		t.Fatal("quit did not flip runner.quit")
	}
}

// TestParseSideTIF exercises the internal parsers so their error
// branches are covered without needing a dedicated fixture.
func TestParseSideTIF(t *testing.T) {
	if _, err := parseSide("BUY"); err != nil {
		t.Fatalf("BUY: %v", err)
	}
	if _, err := parseSide("Sell"); err != nil {
		t.Fatalf("Sell: %v", err)
	}
	if _, err := parseSide("nope"); err == nil {
		t.Fatal("expected parseSide error")
	}
	if _, err := parseTIF(""); err != nil {
		t.Fatalf("empty tif: %v", err)
	}
	if _, err := parseTIF("GTC"); err != nil {
		t.Fatalf("GTC: %v", err)
	}
	if _, err := parseTIF("IOC"); err != nil {
		t.Fatalf("IOC: %v", err)
	}
	if _, err := parseTIF("FOK"); err != nil {
		t.Fatalf("FOK: %v", err)
	}
	if _, err := parseTIF("banana"); err == nil {
		t.Fatal("expected parseTIF error")
	}
}

// TestExecuteValueErrors covers Execute branches that fail before
// reaching the engine: bad side, bad tif, bad price/qty.
func TestExecuteValueErrors(t *testing.T) {
	runner, _, _, cleanup := newRunnerHarness(t)
	defer cleanup()
	ctx := context.Background()

	cases := []Command{
		{Kind: CmdPlace, Side: "??", Symbol: "BTCBRL", Qty: "1", Price: "1", Account: "a", TIF: "gtc"},
		{Kind: CmdPlace, Side: "buy", Symbol: "BTCBRL", Qty: "1", Price: "1", Account: "a", TIF: "weird"},
		{Kind: CmdPlace, Side: "buy", Symbol: "BTCBRL", Qty: "1", Price: "bad", Account: "a", TIF: "gtc"},
		{Kind: CmdPlace, Side: "buy", Symbol: "BTCBRL", Qty: "bad", Price: "1", Account: "a", TIF: "gtc"},
		{Kind: CmdCredit, Account: "a", Asset: "BRL", Amount: "bad"},
		{Kind: CmdDebit, Account: "a", Asset: "BRL", Amount: "bad"},
		{Kind: 9999}, // unhandled kind
	}
	for _, c := range cases {
		if _, err := runner.Execute(ctx, c); err == nil {
			t.Errorf("expected error for %+v", c)
		}
	}
}

// ensure io is referenced — satisfied by bytes.Buffer but keeps the
// intent explicit for future edits.
var _ = io.Discard
