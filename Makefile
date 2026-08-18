.PHONY: all
all: build test fmt vet check clean install

GO ?= /usr/local/go/bin/go

# Stamped into the binary and recorded in every artefact jig writes, so
# output produced by a stale binary is identifiable. The git commit and
# dirty flag are embedded by the toolchain itself; only the version
# string needs passing in.
# Nearest tag only: the commit and dirty flag come from the toolchain,
# so including them here would print them twice.
VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo 0.1.0-dev)
LDFLAGS := -s -w -X github.com/jibbex/jig/internal/buildinfo.Version=$(VERSION)

# third_party/ holds the llama.cpp submodule, which sits inside the
# module and carries Go files of its own (including vendored ones under
# node_modules). Every target scopes itself to jig's own packages.
PKGS := ./cmd/... ./internal/...
SRC := $(shell find ./cmd ./internal -name '*.go')

CONFIG_HOME ?= $(if $(XDG_CONFIG_HOME),$(XDG_CONFIG_HOME),$(HOME)/.config)

build: bin/jig

# The Makefile is a prerequisite because it carries the version stamp:
# changing VERSION must produce a new binary even when no source moved.
bin/jig: $(SRC) Makefile
	$(GO) build -ldflags "$(LDFLAGS)" -o bin/jig ./cmd/jig

test:
	$(GO) test $(PKGS)

fmt:
	$(GO) fmt $(PKGS)

vet:
	$(GO) vet $(PKGS)

# Fails on unformatted files rather than rewriting them, for CI.
check: vet
	@unformatted=$$(gofmt -l ./cmd ./internal); \
	if [ -n "$$unformatted" ]; then \
		echo "not gofmt'd:"; echo "$$unformatted"; exit 1; \
	fi
	$(GO) test $(PKGS)

clean:
	rm -rf bin/

# The model registry ships with the binary: an installed jig has no
# checkout to read benchmarks/models.yaml from.
install: build
	install -d ~/.local/bin $(CONFIG_HOME)/jig
	install -m 0755 bin/jig ~/.local/bin/jig
	@if [ -f $(CONFIG_HOME)/jig/models.yaml ]; then \
		echo "keeping existing $(CONFIG_HOME)/jig/models.yaml"; \
	else \
		install -m 0644 benchmarks/models.yaml $(CONFIG_HOME)/jig/models.yaml; \
		echo "installed registry to $(CONFIG_HOME)/jig/models.yaml"; \
	fi

.PHONY: help
help:
	@echo "Usage: make [command]"
	@echo ""
	@echo "Commands:"
	@echo "  all           	: Builds and copies binaries."
	@echo "  build  		: Compiles the application for Linux AMD64."
	@echo "  test     		: Create and runs unit-tests."
	@echo "  fmt  			: Formats Go source."
	@echo "  vet    		: Runs the compiled server application. Requires environment variables."
	@echo "  check         	: Runs the compiled CLI application. Pass arguments with ARGS=\"...\""
	@echo "  clean         	: Removes compiled binaries." 
	@echo "  install       	: Installs jig to PATH"
	@echo "  help          	: Displays this help message."