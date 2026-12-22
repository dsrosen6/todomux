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

# internal/tui alone can take longer than Go's default limit of 10 minutes.
test:
	go test -race -timeout 40m ./...

vet:
	go vet ./...

# The dev lab (docs/agents/lab.md): two LXD containers standing in for a
# server and a client, so that serve install, the service and connecting can
# be tried without touching the real install on this machine.

LAB_SERVER = todomux-dev-server
LAB_CLIENT = todomux-dev-client
LAB_IMAGE ?= ubuntu:26.04
LAB_USER = ubuntu
LAB_UID = 1000
LAB_BIN = /home/$(LAB_USER)/go/bin
LAB_BUILD = /tmp/todomux-lab/todomux
ON ?= server

# Run a command as the lab user in a container, in a login shell (so its
# PATH has ~/go/bin), with the environment systemctl --user needs.
lab_exec = lxc exec $(1) --user $(LAB_UID) --group $(LAB_UID) --cwd /home/$(LAB_USER) \
	--env HOME=/home/$(LAB_USER) --env USER=$(LAB_USER) --env LOGNAME=$(LAB_USER) \
	--env XDG_RUNTIME_DIR=/run/user/$(LAB_UID) -- bash -l

.PHONY: lab-up lab-push lab-connect lab-client lab-sh lab-down

# Create and start both containers unless they are, each with the lab user
# lingering (so its services run without a login) and ~/go/bin on its PATH.
# Running it again changes nothing. Sets LXD up first if it never was.
lab-up:
	@if [ -z "$$(lxc storage list -f csv)" ]; then \
		echo "LXD has no storage pool: lxd init --auto"; lxd init --auto || exit 1; \
	fi
	@for c in $(LAB_SERVER) $(LAB_CLIENT); do \
		if ! lxc info $$c >/dev/null 2>&1; then \
			lxc launch $(LAB_IMAGE) $$c </dev/null || exit 1; \
		elif [ "$$(lxc list $$c -f csv -c s)" != RUNNING ]; then \
			lxc start $$c || exit 1; \
		fi; \
		lxc exec $$c -- cloud-init status --wait >/dev/null; \
		lxc exec $$c -- sh -c '\
			test -e /var/lib/systemd/linger/$(LAB_USER) || loginctl enable-linger $(LAB_USER); \
			test -e /etc/profile.d/todomux-lab.sh || echo "PATH=\"\$$HOME/go/bin:\$$PATH\"" >/etc/profile.d/todomux-lab.sh; \
			test -d $(LAB_BIN) || install -d -o $(LAB_USER) -g $(LAB_USER) /home/$(LAB_USER)/go $(LAB_BIN)' || exit 1; \
		echo "$$c: running, $$(lxc list $$c -f csv -c 4 | cut -d' ' -f1)"; \
	done

# Build the working tree without version control info, so it reports dev
# even at a tag, and put it in both containers at ~/go/bin/todomux, where
# go install would. The file is replaced, not written into, as a running
# service has it open.
lab-push:
	@mkdir -p $(dir $(LAB_BUILD))
	CGO_ENABLED=0 go build -buildvcs=false -o $(LAB_BUILD) .
	@for c in $(LAB_SERVER) $(LAB_CLIENT); do \
		lxc file push --uid $(LAB_UID) --gid $(LAB_UID) --mode 0755 $(LAB_BUILD) $$c$(LAB_BIN)/todomux.new || exit 1; \
		lxc exec $$c -- mv $(LAB_BIN)/todomux.new $(LAB_BIN)/todomux || exit 1; \
		echo "$$c: $(LAB_BIN)/todomux"; \
	done

# Point the client at the server: put the server's connection code in the
# client's config file, as Connect to a server in the app would. The code
# goes from one container to the other without being shown.
lab-connect:
	@$(call lab_exec,$(LAB_SERVER)) -c 'todomux serve code' | grep '^todomux_' | \
		$(call lab_exec,$(LAB_CLIENT)) -c 'python3 -c "$(LAB_SET_SERVER)" "$$(todomux config path | sed -n "s/^config: *//p")"'
	@$(call lab_exec,$(LAB_CLIENT)) -c 'todomux config path | grep ^server'

# Python that sets "server" in the JSON config file argv[1] names, keeping
# the rest, to the code on stdin; the file is its owner's alone (0600).
LAB_SET_SERVER = import json, os, sys; p = sys.argv[1]; \
	c = json.load(open(p)) if os.path.exists(p) else {}; c[\"server\"] = sys.stdin.read().strip(); \
	os.makedirs(os.path.dirname(p), exist_ok=True); os.umask(0o077); \
	f = open(p + \".new\", \"w\"); json.dump(c, f, indent=2); f.close(); os.replace(p + \".new\", p)

# Open the TUI in the client container.
lab-client:
	@$(call lab_exec,$(LAB_CLIENT)) -c todomux

# Run CMD as the lab user in the container ON names (server, the default, or
# client), or open a shell there without CMD:
#   make lab-sh CMD='todomux serve install --listen private:8636'
#   make lab-sh ON=client CMD='todomux show'
lab-sh:
	@$(call lab_exec,todomux-dev-$(ON)) $(if $(CMD),-c '$(CMD)')

# Delete both containers, and everything in them.
lab-down:
	@for c in $(LAB_SERVER) $(LAB_CLIENT); do \
		if lxc info $$c >/dev/null 2>&1; then lxc delete --force $$c || exit 1; echo "$$c: deleted"; fi; \
	done
