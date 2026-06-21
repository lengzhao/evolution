.PHONY: build test clean

BINARY := evolution-plugin/bin/evolution

build:
	GOOS=$${GOOS:-$$(go env GOOS)} \
	GOARCH=$${GOARCH:-$$(go env GOARCH)} \
	go build -o $(BINARY) ./cmd/evolution

test:
	go test ./...

clean:
	rm -f $(BINARY)
