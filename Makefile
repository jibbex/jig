.PHONY: build test clean

GO ?= /usr/local/go/bin/go
LDFLAGS := -s -w

build: bin/jig

bin/jig: $(shell find . -name '*.go' -not -path './testdata/*')
	$(GO) build -ldflags "$(LDFLAGS)" -o bin/jig ./cmd/jig

test:
	$(GO) test ./...

clean:
	rm -rf bin/

install: build
	cp bin/jig ~/.local/bin/jig
