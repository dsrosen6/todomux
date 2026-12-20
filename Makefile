# Shortcuts for working on todomux.

TRY_DIR ?= /tmp/todomux-try
DEMO_DIR ?= /tmp/todomux-demo

# Your real config file, where todomux itself looks for it. try and demo
# never use it directly: they read a copy (see copy-config). Set it empty
# (REAL_CONFIG=) to start them with no config at all.
REAL_CONFIG ?= $(or $(filter /%,$(XDG_CONFIG_HOME)),$(HOME)/.config)/todomux/config.json

.PHONY: build try try-fresh demo test vet

# Build the todomux binary in the repo root.
build:
	go build -o todomux .

# copy-config,DIR copies $(REAL_CONFIG), if there is one, to
# DIR/config/todomux/config.json, unless a copy is there already. Its
# server, token and db are left out, so the copy never reaches the real
# server or database and no secret lands in /tmp. todomux is then run with
# XDG_CONFIG_HOME=DIR/config: the theme and other settings carry over, and
# whatever the Settings menu changes stays in DIR.
define copy-config
	@mkdir -p $(1)/config/todomux
	@if [ -n "$(REAL_CONFIG)" ] && [ -f "$(REAL_CONFIG)" ] && [ ! -e $(1)/config/todomux/config.json ]; then \
		command -v jq >/dev/null || { echo "copying $(REAL_CONFIG) needs jq; install it, or run with REAL_CONFIG= for no config" >&2; exit 1; }; \
		jq 'del(.server, .token, .db)' "$(REAL_CONFIG)" > $(1)/config/todomux/config.json.tmp \
			|| { rm -f $(1)/config/todomux/config.json.tmp; echo "$(REAL_CONFIG) isn't JSON; fix it, or run with REAL_CONFIG= for no config" >&2; exit 1; }; \
		mv $(1)/config/todomux/config.json.tmp $(1)/config/todomux/config.json; \
		echo "config copied from $(REAL_CONFIG) to $(1)/config/todomux/config.json"; \
	fi
endef

# Build, then open todomux on a throwaway database in $(TRY_DIR). Nothing
# of yours is used or changed: the config is a copy of yours in
# $(TRY_DIR)/config, made on the first run (see copy-config), and the state
# file (last open canvas) goes in $(TRY_DIR)/state.
try: build
	$(call copy-config,$(TRY_DIR))
	XDG_CONFIG_HOME=$(TRY_DIR)/config XDG_STATE_HOME=$(TRY_DIR)/state ./todomux --db $(TRY_DIR)/try.db

# Like try, but starts from an empty database (a first launch) and a fresh
# copy of your config.
try-fresh:
	rm -rf $(TRY_DIR)
	@$(MAKE) --no-print-directory try

# Build, then open todomux on a new database in $(DEMO_DIR) filled with the
# demo data (internal/demo): the same collections, views and canvases on
# every run, with dates relative to today. $(DEMO_DIR) is wiped first, so
# nothing changed in one run carries over to the next; the config is a fresh
# copy of yours each time (see copy-config).
demo: build
	rm -rf $(DEMO_DIR)
	$(call copy-config,$(DEMO_DIR))
	go run ./cmd/todomux-demo -db $(DEMO_DIR)/demo.db
	XDG_CONFIG_HOME=$(DEMO_DIR)/config XDG_STATE_HOME=$(DEMO_DIR)/state ./todomux --db $(DEMO_DIR)/demo.db

test:
	go test -race ./...

vet:
	go vet ./...
