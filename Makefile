.PHONY: build test bench vet fmt clean install

BIN := bin/photree
PKG := ./...

build:
	@mkdir -p bin
	go build -o $(BIN) ./cmd/photree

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
