.PHONY: build test clean release-build

BINARY := evolution-plugin/bin/evolution
DIST := dist
PLATFORMS := darwin-amd64 darwin-arm64 linux-amd64 linux-arm64

build:
	GOOS=$${GOOS:-$$(go env GOOS)} \
	GOARCH=$${GOARCH:-$$(go env GOARCH)} \
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/evolution
	chmod +x $(BINARY)

test:
	go test ./...

clean:
	rm -f $(BINARY)
	rm -rf $(DIST)

# Build all release binaries into dist/ (matches GitHub Release asset names)
release-build: clean
	@mkdir -p $(DIST)
	@for p in $(PLATFORMS); do \
		os=$${p%-*}; arch=$${p#*-}; \
		if [ "$$arch" = "amd64" ]; then goarch=amd64; else goarch=$$arch; fi; \
		echo "building evolution-$$p..."; \
		GOOS=$$os GOARCH=$$goarch CGO_ENABLED=0 \
		  go build -trimpath -ldflags="-s -w" -o $(DIST)/evolution-$$p ./cmd/evolution; \
		chmod +x $(DIST)/evolution-$$p; \
	done

# Verify npm package contents before publish
npm-pack-check:
	cd evolution-plugin && npm pack --dry-run
