.PHONY: build test bench vet fmt clean install

BIN := bin/photree
PKG := ./...

# git describe があれば使う (タグ or commit hash、dirty フラグ付き)。無ければ "dev"。
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

build:
	@mkdir -p bin
	go build -ldflags "-X main.Version=$(VERSION)" -o $(BIN) ./cmd/photree

test:
	go test $(PKG)

bench:
	go test -bench=. -benchmem -run=^$$ $(PKG)

vet:
	go vet $(PKG)

fmt:
	gofmt -w .

clean:
	rm -rf bin coverage.out coverage.html

install: build
	cp $(BIN) $${GOBIN:-$$HOME/bin}/photree
