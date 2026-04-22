package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/cMarianno/clob/internal/account"
	"github.com/cMarianno/clob/internal/cli"
	"github.com/cMarianno/clob/internal/engine"
)

const version = "1.0.0"

func main() {
	var (
		repl    bool
		seed    string
		showVer bool
	)
	flag.BoolVar(&repl, "repl", false, "force REPL mode regardless of stdin type")
	flag.StringVar(&seed, "seed", "", "file with initial commands to run before reading stdin")
	flag.BoolVar(&showVer, "version", false, "print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "clob v%s — in-memory Central Limit Order Book\n\n", version)
		fmt.Fprintf(os.Stderr, "Usage: %s [flags]\n\nFlags:\n", os.Args[0])
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nModes:\n")
		fmt.Fprintf(os.Stderr, "  Batch:  clob < script.in\n")
		fmt.Fprintf(os.Stderr, "  REPL:   clob    (when stdin is a TTY)\n")
	}
	flag.Parse()

	if showVer {
		fmt.Printf("clob v%s\n", version)
		return
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	accounts := account.NewManager()
	insts := engine.NewInMemoryInstruments()
	eng := engine.New(accounts, insts)

	evDone := make(chan struct{})
	go func() {
		defer close(evDone)
		for range eng.Events() {
		}
	}()

	runDone := make(chan error, 1)
	go func() {
		runDone <- eng.Run(ctx)
	}()

	prompt := ""
	isTTY := isTerminal(os.Stdin)
	if repl || isTTY {
		prompt = "> "
	}

	runner := cli.NewRunner(eng, insts, os.Stdout, os.Stderr, prompt)

	if seed != "" {
		seedRunner := cli.NewRunner(eng, insts, os.Stdout, os.Stderr, "")
		f, err := os.Open(seed)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed: %s\n", err)
			cancel()
			<-runDone
			<-evDone
			os.Exit(1)
		}
		if err := seedRunner.Run(ctx, f); err != nil {
			f.Close()
			fmt.Fprintf(os.Stderr, "seed: %s\n", err)
			cancel()
			<-runDone
			<-evDone
			os.Exit(1)
		}
		f.Close()
	}

	if prompt != "" {
		fmt.Fprintf(os.Stdout, "clob v%s — type 'help' for commands, 'quit' to exit.\n", version)
	}

	if err := runner.Run(ctx, os.Stdin); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(os.Stderr, "runner: %s\n", err)
		cancel()
		<-runDone
		<-evDone
		os.Exit(1)
	}

	cancel()
	<-runDone
	<-evDone
}

func isTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	
	info, err := f.Stat()

	if err != nil {
		return false
	}

	if info.Mode()&os.ModeCharDevice == 0 {
		return false
	}

	switch f.Name() {
	case "/dev/null", "NUL":
		return false
	}
	return true
}
