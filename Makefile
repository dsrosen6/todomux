# Shortcuts for working on todomux.

TRY_DIR ?= /tmp/todomux-try
DEMO_DIR ?= /tmp/todomux-demo

.PHONY: build try try-fresh demo test vet

# Build the todomux binary in the repo root.
build:
	go build -o todomux .

# Build, then open todomux on a throwaway database in $(TRY_DIR). Your real
# config is used; the state file (last open canvas) goes in $(TRY_DIR) too,
# so your real one is left alone.
try: build
	@mkdir -p $(TRY_DIR)
	XDG_STATE_HOME=$(TRY_DIR)/state ./todomux --db $(TRY_DIR)/try.db

# Like try, but starts from an empty database (a first launch).
try-fresh:
	rm -rf $(TRY_DIR)
	@$(MAKE) --no-print-directory try

# Build, then open todomux on a new database in $(DEMO_DIR) filled with the
# demo data (internal/demo): the same collections, views and canvases on
# every run, with dates relative to today. $(DEMO_DIR) is wiped first, so
# nothing changed in one run carries over to the next.
demo: build
	rm -rf $(DEMO_DIR)
	go run ./cmd/todomux-demo -db $(DEMO_DIR)/demo.db
	XDG_STATE_HOME=$(DEMO_DIR)/state ./todomux --db $(DEMO_DIR)/demo.db

test:
	go test -race ./...

vet:
	go vet ./...
