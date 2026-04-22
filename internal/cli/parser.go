// Package cli: line-oriented REPL/batch interface.
package cli

import (
	"errors"
	"fmt"
	"strings"
)

type CommandKind int

const (
	CmdUnknown CommandKind = iota
	CmdHelp
	CmdQuit
	CmdRegister
	CmdCredit
	CmdDebit
	CmdPlace
	CmdCancel
	CmdBook
	CmdBalance
	CmdOrders
	CmdTrades
	CmdHistory
)

// Command is a flat union; switching on Kind beats a sealed interface here.
type Command struct {
	Kind    CommandKind
	Symbol  string
	Base    string
	Quote   string
	Account string
	Asset   string
	Amount  string
	Side    string
	Qty     string
	Price   string
	TIF     string
	OrderID string
	Depth   int
	Limit   int
}

var ErrEmptyLine = errors.New("cli: empty line")

// Parse converts one line to a Command; value validation is deferred to the engine.
func Parse(line string) (Command, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return Command{}, ErrEmptyLine
	}
	fields := strings.Fields(line)
	verb := strings.ToLower(fields[0])
	args := fields[1:]

	switch verb {
	case "help", "?":
		return Command{Kind: CmdHelp}, nil
	case "quit", "exit":
		return Command{Kind: CmdQuit}, nil
	case "register":
		if len(args) != 3 {
			return Command{}, fmt.Errorf("usage: register <symbol> <base> <quote>")
		}
		return Command{Kind: CmdRegister, Symbol: args[0], Base: args[1], Quote: args[2]}, nil
	case "credit":
		if len(args) != 3 {
			return Command{}, fmt.Errorf("usage: credit <account> <asset> <amount>")
		}
		return Command{Kind: CmdCredit, Account: args[0], Asset: args[1], Amount: args[2]}, nil
	case "debit":
		if len(args) != 3 {
			return Command{}, fmt.Errorf("usage: debit <account> <asset> <amount>")
		}
		return Command{Kind: CmdDebit, Account: args[0], Asset: args[1], Amount: args[2]}, nil
	case "place":
		// place <buy|sell> <symbol> <qty> <price> <account> [--ioc|--fok]
		if len(args) < 5 || len(args) > 6 {
			return Command{}, fmt.Errorf("usage: place <buy|sell> <symbol> <qty> <price> <account> [--ioc|--fok]")
		}
		tif := "gtc"
		if len(args) == 6 {
			switch args[5] {
			case "--ioc":
				tif = "ioc"
			case "--fok":
				tif = "fok"
			case "--gtc":
				tif = "gtc"
			default:
				return Command{}, fmt.Errorf("unknown flag %q (expected --ioc, --fok, --gtc)", args[5])
			}
		}
		return Command{
			Kind:    CmdPlace,
			Side:    strings.ToLower(args[0]),
			Symbol:  args[1],
			Qty:     args[2],
			Price:   args[3],
			Account: args[4],
			TIF:     tif,
		}, nil
	case "cancel":
		if len(args) != 1 {
			return Command{}, fmt.Errorf("usage: cancel <order_id>")
		}
		return Command{Kind: CmdCancel, OrderID: args[0]}, nil
	case "book":
		if len(args) < 1 || len(args) > 2 {
			return Command{}, fmt.Errorf("usage: book <symbol> [depth]")
		}
		depth := 10
		if len(args) == 2 {
			n, err := atoiPositive(args[1])
			if err != nil {
				return Command{}, fmt.Errorf("depth: %v", err)
			}
			depth = n
		}
		return Command{Kind: CmdBook, Symbol: args[0], Depth: depth}, nil
	case "balance":
		if len(args) != 1 {
			return Command{}, fmt.Errorf("usage: balance <account>")
		}
		return Command{Kind: CmdBalance, Account: args[0]}, nil
	case "orders":
		if len(args) != 1 {
			return Command{}, fmt.Errorf("usage: orders <account>")
		}
		return Command{Kind: CmdOrders, Account: args[0]}, nil
	case "trades":
		if len(args) < 1 || len(args) > 2 {
			return Command{}, fmt.Errorf("usage: trades <symbol> [limit]")
		}
		limit := 20
		if len(args) == 2 {
			n, err := atoiPositive(args[1])
			if err != nil {
				return Command{}, fmt.Errorf("limit: %v", err)
			}
			limit = n
		}
		return Command{Kind: CmdTrades, Symbol: args[0], Limit: limit}, nil
	case "history":
		if len(args) < 1 || len(args) > 2 {
			return Command{}, fmt.Errorf("usage: history <account> [limit]")
		}
		limit := 20
		if len(args) == 2 {
			n, err := atoiPositive(args[1])
			if err != nil {
				return Command{}, fmt.Errorf("limit: %v", err)
			}
			limit = n
		}
		return Command{Kind: CmdHistory, Account: args[0], Limit: limit}, nil
	default:
		return Command{}, fmt.Errorf("unknown command %q (try 'help')", verb)
	}
}

// atoiPositive rejects 0 and negatives; silently defaulting is worse than erroring.
func atoiPositive(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, fmt.Errorf("empty number")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not a positive integer: %q", s)
		}
		n = n*10 + int(r-'0')
		if n > 1_000_000 {
			return 0, fmt.Errorf("number too large: %q", s)
		}
	}
	if n == 0 {
		return 0, fmt.Errorf("must be positive: %q", s)
	}
	return n, nil
}
