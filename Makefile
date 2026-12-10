# install links the module into Rex's config dir and adds one line to init.lua.
REX_DIR ?= $(or $(XDG_CONFIG_HOME),$(HOME)/.config)/rex
INIT    := $(REX_DIR)/init.lua
LINE    := require("dissonauro").setup({}) -- dissonauro

BIN_DIR ?= $(HOME)/.local/bin

.PHONY: install uninstall reload test build install-bin

# build compiles the overlay binary into ./bin.
build:
	go build -o bin/dissonauro ./cmd/dissonauro

# install-bin puts the overlay on this server's PATH (~/.local/bin).
install-bin: build
	mkdir -p "$(BIN_DIR)"
	install -m 755 bin/dissonauro "$(BIN_DIR)/dissonauro"

install:
	mkdir -p "$(REX_DIR)"
	ln -sfn "$(CURDIR)/lua/dissonauro" "$(REX_DIR)/dissonauro"
	touch "$(INIT)"
	grep -q -- '-- dissonauro$$' "$(INIT)" || echo '$(LINE)' >> "$(INIT)"
	$(MAKE) reload

uninstall:
	rm -f "$(REX_DIR)/dissonauro"
	[ ! -f "$(INIT)" ] || sed -i.bak '/-- dissonauro$$/d' "$(INIT)"
	$(MAKE) reload

# reload makes the server read its config again. A failure (no rex CLI, no
# server here) does not fail the install: a Mac's app keys need Reload Config.
reload:
	-rex config reload
	@echo "In the Rex app, run Reload Config from the command palette to apply the keys."

test:
	./scripts/sandbox-test.sh
	./scripts/install-test.sh
