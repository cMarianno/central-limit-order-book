package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/cMarianno/clob/internal/domain"
	"github.com/cMarianno/clob/internal/engine"
	"github.com/cMarianno/clob/internal/money"
)

type Runner struct {
	engine      *engine.Engine
	instruments InstrumentRegistrar
	out         io.Writer
	err         io.Writer
	prompt      string

	quit bool
}

type InstrumentRegistrar interface {
	Register(sym domain.Symbol, base, quote domain.Asset) error
}

// NewRunner: prompt="" disables the REPL prompt (batch mode).
func NewRunner(eng *engine.Engine, insts InstrumentRegistrar, out, errOut io.Writer, prompt string) *Runner {
	return &Runner{
		engine:      eng,
		instruments: insts,
		out:         out,
		err:         errOut,
		prompt:      prompt,
	}
}

// Run loops until quit/EOF/ctx; parse errors don't stop the loop so scripts survive typos.
func (r *Runner) Run(ctx context.Context, in io.Reader) error {
	scanner := bufio.NewScanner(in)
	for !r.quit {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r.prompt != "" {
			fmt.Fprint(r.out, r.prompt)
		}
		if !scanner.Scan() {
			break
		}
		line := scanner.Text()
		cmd, err := Parse(line)
		if err != nil {
			if errors.Is(err, ErrEmptyLine) {
				continue
			}
			fmt.Fprintf(r.err, "ERR: %s\n", err)
			continue
		}
		if out, execErr := r.Execute(ctx, cmd); execErr != nil {
			fmt.Fprintf(r.err, "ERR: %s\n", execErr)
		} else if out != "" {
			fmt.Fprintln(r.out, out)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return nil
}

// Execute dispatches a parsed command and returns the rendered output (no I/O).
func (r *Runner) Execute(ctx context.Context, cmd Command) (string, error) {
	switch cmd.Kind {
	case CmdHelp:
		return helpText, nil
	case CmdQuit:
		r.quit = true
		return "bye", nil
	case CmdRegister:
		if err := r.instruments.Register(domain.Symbol(cmd.Symbol), domain.Asset(cmd.Base), domain.Asset(cmd.Quote)); err != nil {
			return "", err
		}
		return fmt.Sprintf("OK registered %s (%s/%s)", cmd.Symbol, cmd.Base, cmd.Quote), nil
	case CmdCredit:
		amt, err := money.Parse(cmd.Amount)
		if err != nil {
			return "", err
		}
		if err := r.engine.Credit(ctx, domain.AccountID(cmd.Account), domain.Asset(cmd.Asset), amt); err != nil {
			return "", err
		}
		return fmt.Sprintf("OK credited %s %s to %s", amt, cmd.Asset, cmd.Account), nil
	case CmdDebit:
		amt, err := money.Parse(cmd.Amount)
		if err != nil {
			return "", err
		}
		if err := r.engine.Debit(ctx, domain.AccountID(cmd.Account), domain.Asset(cmd.Asset), amt); err != nil {
			return "", err
		}
		return fmt.Sprintf("OK debited %s %s from %s", amt, cmd.Asset, cmd.Account), nil
	case CmdPlace:
		side, err := parseSide(cmd.Side)
		if err != nil {
			return "", err
		}
		tif, err := parseTIF(cmd.TIF)
		if err != nil {
			return "", err
		}
		price, err := money.Parse(cmd.Price)
		if err != nil {
			return "", fmt.Errorf("price: %w", err)
		}
		qty, err := money.Parse(cmd.Qty)
		if err != nil {
			return "", fmt.Errorf("qty: %w", err)
		}
		res, err := r.engine.PlaceOrder(ctx, domain.AccountID(cmd.Account), domain.Symbol(cmd.Symbol), side, price, qty, tif)
		if err != nil {
			return "", err
		}
		return formatPlaceResult(res), nil
	case CmdCancel:
		res, err := r.engine.CancelOrder(ctx, domain.OrderID(cmd.OrderID))
		if err != nil {
			return "", err
		}
		return formatCancelResult(res), nil
	case CmdBook:
		snap, err := r.engine.BookSnapshot(ctx, domain.Symbol(cmd.Symbol), cmd.Depth)
		if err != nil {
			return "", err
		}
		return formatBook(snap), nil
	case CmdBalance:
		bals, err := r.engine.Balance(ctx, domain.AccountID(cmd.Account))
		if err != nil {
			return "", err
		}
		return formatBalances(domain.AccountID(cmd.Account), bals), nil
	case CmdOrders:
		orders, err := r.engine.OrdersByAccount(ctx, domain.AccountID(cmd.Account))
		if err != nil {
			return "", err
		}
		return formatOrders(domain.AccountID(cmd.Account), orders), nil
	case CmdTrades:
		trades, err := r.engine.Trades(ctx, domain.Symbol(cmd.Symbol), cmd.Limit)
		if err != nil {
			return "", err
		}
		return formatTrades(domain.Symbol(cmd.Symbol), trades), nil
	case CmdHistory:
		trades, err := r.engine.TradesByAccount(ctx, domain.AccountID(cmd.Account), cmd.Limit)
		if err != nil {
			return "", err
		}
		return formatHistory(domain.AccountID(cmd.Account), trades), nil
	default:
		return "", fmt.Errorf("unhandled command kind %d", cmd.Kind)
	}
}

func parseSide(s string) (domain.Side, error) {
	switch strings.ToLower(s) {
	case "buy", "b":
		return domain.SideBuy, nil
	case "sell", "s":
		return domain.SideSell, nil
	default:
		return domain.SideUnknown, fmt.Errorf("side: expected buy or sell, got %q", s)
	}
}

func parseTIF(s string) (domain.TimeInForce, error) {
	switch strings.ToLower(s) {
	case "", "gtc":
		return domain.TimeInForceGTC, nil
	case "ioc":
		return domain.TimeInForceIOC, nil
	case "fok":
		return domain.TimeInForceFOK, nil
	default:
		return domain.TimeInForceUnknown, fmt.Errorf("tif: expected gtc|ioc|fok, got %q", s)
	}
}

const helpText = `Commands:
  help                                         show this help
  quit | exit                                  leave the REPL
  register <symbol> <base> <quote>             register an instrument
  credit <account> <asset> <amount>            top up available balance
  debit <account> <asset> <amount>             withdraw from available
  place <buy|sell> <symbol> <qty> <price> <account> [--ioc|--fok]
                                                submit a limit order
  cancel <order_id>                            cancel a resting order
  book <symbol> [depth=10]                     print book snapshot
  balance <account>                            print all balances
  orders <account>                             list resting orders
  trades <symbol> [limit=20]                   print trade tape
  history <account> [limit=20]                 print account trade history`
