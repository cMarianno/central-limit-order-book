# Central Limit Order Book

In-memory Central Limit Order Book + matching engine written in Go, using
**only the standard library**. Single-process, single-binary, driven by a
line-oriented CLI that works in both batch and REPL mode.

Supports:
- Limit orders with GTC, IOC and FOK time-in-force.
- Price-time priority with FIFO queues at each price level.
- Price improvement for taker buys (reserved at limit, released on better fill).
- Self-trade prevention (policy: **EXPIRE_TAKER**, same as Binance spot).
- Balance ledger with `available` / `reserved` split and atomic transfers.
- Event stream (`OrderPlaced`, `TradeExecuted`, `OrderCanceled`, `OrderRejected`).
- Deterministic acceptance tests backed by `.in` / `.expected` fixtures.

---

## Build & test

```sh
make build            # → bin/clob
make test             # unit tests
make test-race        # with the race detector
make bench            # benchmarks (tempo/op, allocs/op)
make coverage         # coverage.out + coverage.html
make ci               # vet + race tests (GitHub Actions-ready)
```

No external dependencies are required beyond a Go 1.22 toolchain.

---

## Running

### REPL mode (interactive, when stdin is a TTY)

```sh
./bin/clob
```

### Batch mode (stdin is a file or pipe)

```sh
./bin/clob < internal/cli/testdata/demo_simple.in
```

### Seed + REPL (load a script, then drop into a prompt)

```sh
./bin/clob --seed internal/cli/testdata/demo_simple.in
```

### Quick demo

```sh
make demo
```

---

## CLI commands

```
help                                        show this help
quit | exit                                 leave the REPL
register <symbol> <base> <quote>            register an instrument
credit <account> <asset> <amount>           top up available balance
debit <account> <asset> <amount>            withdraw from available
place <buy|sell> <symbol> <qty> <price> <account> [--ioc|--fok|--gtc]
                                            submit a limit order (GTC default)
cancel <order_id>                           cancel a resting order
book <symbol> [depth=10]                    print book snapshot
balance <account>                           print all balances
orders <account>                            list resting orders
trades <symbol> [limit=20]                  print trade tape
history <account> [limit=20]                print account trade history
```

Lines starting with `#` are treated as comments (no-op). Errors are printed to
`stderr` with the prefix `ERR:`; successful responses to `stdout` as `OK ...`.

Example session:

```
> register BTCBRL BTC BRL
OK registered BTCBRL (BTC/BRL)
> credit acc-A BRL 1000000
OK credited 1000000.00000000 BRL to acc-A
> credit acc-B BTC 10
OK credited 10.00000000 BTC to acc-B
> place buy BTCBRL 1.0 500000 acc-A
OK order=ord-1 status=new remaining=1.00000000
> place sell BTCBRL 0.6 499000 acc-B
OK order=ord-2 status=filled remaining=0.00000000
  trade=trade-1 price=500000.00000000 qty=0.60000000 maker=ord-1 taker=ord-2
> book BTCBRL
BTCBRL
  BIDS:
    500000.00000000  0.40000000  (1 order)
  ASKS:
    <empty>
```

---

## Architecture

```
 cmd/clob/             Entry point. Flag parsing, TTY detection, signal
                       handling. Wires CLI Runner to the Engine actor.
 internal/cli/         Line parser + Runner. Golden-file tests under
                       testdata/ keep the CLI contract frozen.
 internal/engine/      Matching engine. Actor-loop (Run) owns every book
                       and trade log. Sync wrappers validate + enqueue +
                       wait for reply. Emits events on a channel.
 internal/book/        Per-instrument order book. map[price]*level with
                       container/heap on the outer price ordering,
                       container/list for the FIFO at each level, and an
                       orderID index for O(1) cancel.
 internal/account/     Balance ledger. sync.RWMutex, (Credit / Debit /
                       Reserve / Release / Transfer) primitives with
                       atomic semantics per call.
 internal/domain/      Pure value objects: Order, Trade, Instrument,
                       enums, ID types. No I/O, no concurrency.
 internal/money/       int64 fixed-point Amount with scale 8. Notional
                       uses math/big to avoid int64 overflow on
                       price*quantity.
```

### Key decisions

| # | Decision | Rationale (one line) |
|---|----------|----------------------|
| D1 | `int64` fixed-point with scale 8 for all money | Exact arithmetic, deterministic round-trip, stdlib-only; `math/big` only on the notional product. |
| D2 | `map[price]*level` + `container/heap` + `container/list` + `orderID → locator` index | O(log n) best-level, O(1) FIFO operations, O(1) cancel by id. |
| D3 | Single-goroutine actor per process, commands via channel | Deterministic ordering, no book-level locks, shutdown via context cancel. |
| D4 | Layered `internal/{money, domain, account, book, engine, cli}` | Respects dependency direction (domain at the core), no hexagonal ceremony. |
| D5 | CLI-only interface (batch + REPL) | Enunciado pede stdlib-only and clarity; HTTP/gRPC would be noise. |
| D6 | STP policy: EXPIRE_TAKER (skip same-account makers, cancel taker remainder) | Matches Binance spot behaviour; avoids same-account crossed book. |
| D7 | In-memory only, events on a lossy channel | Durability belongs in a WAL; MVP declares the trade-off explicitly. |

### Flow of a BUY order

```
 stdin → cli.Parse → cli.Runner.Execute
                           │
                           │  engine.PlaceOrder(ctx, ...)
                           ▼
        ┌──────── Sync wrapper (caller goroutine) ────────┐
        │ - validate (empty, signs, sides, tif)           │
        │ - build placeCmd{reply: chan PlaceResult, 1}    │
        │ - commands <- placeCmd                          │
        │ - <-reply                                       │
        └──────────────────────┬──────────────────────────┘
                               │ channel
                               ▼
        ┌──────── Engine.Run actor goroutine ─────────────┐
        │ handlePlace:                                    │
        │   1. Instruments.Lookup(symbol)                 │
        │   2. reservationFor(side, price, qty)           │
        │   3. FOK pre-check (if applicable)              │
        │   4. Accounts.Reserve(account, asset, amount)   │
        │   5. NewOrder(idgen, clock)                     │
        │   6. match loop:                                │
        │        Peek opposite → crosses? same-account?   │
        │        Transfer quote + Transfer base           │
        │        Release price-improvement excess         │
        │        Fill taker, ReduceTop maker              │
        │        recordTrade + emit TradeExecuted         │
        │   7. Post-match: rest (GTC) or cancel (IOC/STP) │
        │   8. emit OrderPlaced                           │
        │   9. reply <- PlaceResult                       │
        └─────────────────────────────────────────────────┘
```

---

## Testing

Test pyramid:

- Unit tests per package (table-driven + edge cases).
- Invariant tests (`internal/engine/invariants_test.go`): conservation of supply, no negative balances, reserved == outstanding obligations, no crossed book after settle, no self-trades.
- Concurrency tests (`internal/engine/concurrency_test.go`): multiple goroutines placing/cancelling under `-race`.
- CLI acceptance tests (`internal/cli/runner_test.go`): every fixture under `internal/cli/testdata/*.in` is fed through the Runner and diffed against its `.expected` peer. Use `go test ./internal/cli/ -run TestRunnerAcceptance -update` to refresh the expected files after an intentional format change.

### Coverage (17 Apr 2026)

| Package | Coverage |
|---------|---------:|
| `internal/money` | 100.0% |
| `internal/domain` | 99.2% |
| `internal/account` | 95.1% |
| `internal/book` | 91.8% |
| `internal/cli` | 87.2% |
| `internal/engine` | 82.5% |

```sh
make coverage && open coverage.html
```

---

## Performance

Numbers from `make bench` on an Apple M4 (darwin/arm64), `-benchtime=500ms`:

| Benchmark | ns/op | B/op | allocs/op |
|-----------|------:|-----:|----------:|
| `engine.PlaceOrder_NoMatch` | 1500 | 947 | 16 |
| `engine.PlaceOrder_FullMatch` | 1753 | 1840 | 16 |
| `engine.PlaceOrder_Partial` | 1585 | 1890 | 16 |
| `engine.Cancel` | 1217 | 457 | 7 |
| `engine.BookSnapshot (depth=10 / 1k levels)` | 83k | 24k | 8 |
| `book.Add` | 544 | 517 | 8 |
| `book.Cancel` | 238 | 0 | 0 |
| `book.Peek` | 8 | 0 | 0 |

---

## What would change in production

- **Durability:** append-only WAL with `fsync` before every ack; periodic snapshot for fast replay.
- **Idempotency:** `client_order_id` on placements with a per-account de-dup window.
- **Replication:** leader election + synchronous followers per shard; shard key = symbol.
- **Transport:** gRPC bidi streaming for market data (`BookUpdate`, `Trade`); REST for admin only.
- **Observability:** Prometheus histograms (place/cancel latency, queue depth, event drops) + structured `slog` logs.
- **Account ledger:** move from in-memory map to a DB with transactions; settle within a DB tx per trade so two legs (quote + base) are atomic together.
- **Fees / tick size / lot size:** per-instrument config, applied in `engine.handlePlace`.
- **STP policies:** configurable per-account (EXPIRE_TAKER vs EXPIRE_MAKER vs EXPIRE_BOTH vs REJECT).
- **Market orders / stop orders:** additional TIF/Type variants plumbed through the same actor.

---

## Repository layout

```
.
├── Makefile
├── README.md
├── INTERVIEW_NOTES.md          (study cheat-sheet, untracked via .gitignore)
├── go.mod
├── bin/                        (build artifacts)
├── cmd/clob/                   (entry point)
└── internal/
    ├── account/                (balance ledger)
    ├── book/                   (order book per instrument)
    ├── cli/                    (parser + runner + fixtures)
    │   └── testdata/           (*.in / *.expected acceptance fixtures)
    ├── domain/                 (pure value objects)
    ├── engine/                 (actor-loop matching engine)
    └── money/                  (int64 fixed-point Amount)
```
