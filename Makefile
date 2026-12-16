# Shortcuts for working on todomux.

TRY_DIR ?= /tmp/todomux-try

.PHONY: build try try-fresh test vet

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

test:
	go test -race ./...

vet:
	go vet ./...
