# Makefile for the CLOB matching engine.
#
# Targets are thin wrappers around the Go toolchain so the project stays
# dependency-free. Use `make help` to list targets.

BINARY   := clob
PKG      := ./...
CMD_PKG  := ./cmd/clob
BIN_DIR  := bin
DEMO_IN  := internal/cli/testdata/demo_simple.in
COV_OUT  := coverage.out
COV_HTML := coverage.html

.PHONY: all help build test test-race vet bench run demo coverage ci clean

all: vet test build

help:
	@echo "Available targets:"
	@echo "  build      - compile the clob binary into $(BIN_DIR)/$(BINARY)"
	@echo "  test       - run unit tests"
	@echo "  test-race  - run unit tests with the race detector"
	@echo "  vet        - run go vet against all packages"
	@echo "  bench      - run benchmarks (-bench=. -benchmem)"
	@echo "  run        - build and execute the clob binary (REPL if TTY)"
	@echo "  demo       - build and pipe $(DEMO_IN) through the CLI"
	@echo "  coverage   - write $(COV_OUT) and render HTML to $(COV_HTML)"
	@echo "  ci         - vet + race tests (the GitHub-Actions-friendly target)"
	@echo "  clean      - remove build artifacts and coverage files"

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(BINARY) $(CMD_PKG)

test:
	go test $(PKG)

test-race:
	go test -race $(PKG)

vet:
	go vet $(PKG)

bench:
	go test -bench=. -benchmem -run=^$$ $(PKG)

run: build
	./$(BIN_DIR)/$(BINARY)

demo: build
	@echo "--- running $(DEMO_IN) through $(BIN_DIR)/$(BINARY) ---"
	./$(BIN_DIR)/$(BINARY) < $(DEMO_IN)

coverage:
	go test -coverprofile=$(COV_OUT) $(PKG)
	go tool cover -html=$(COV_OUT) -o $(COV_HTML)
	@echo "coverage HTML written to $(COV_HTML)"

ci: vet test-race

clean:
	rm -rf $(BIN_DIR) $(COV_OUT) $(COV_HTML)
