VERSION ?= $(shell git describe --tags --always --dirty)
LDFLAGS := -s -w -X github.com/sincerefly/capybara/internal/cli.version=$(VERSION)
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: build build-exifviewer test lint dist

build:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/capybara .

build-exifviewer:
	CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o bin/exifviewer ./tools/exifviewer

test:
	go test -race ./...
	bash tests/release.sh

lint:
	golangci-lint run ./...

# One archive per platform plus SHA256SUMS, as published by the release workflow.
dist:
	rm -rf dist && mkdir -p dist
	set -e; for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		mkdir -p dist/$$os-$$arch; \
		cp LICENSE dist/$$os-$$arch/; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags '$(LDFLAGS)' -o dist/$$os-$$arch/capybara .; \
		tar -C dist/$$os-$$arch -czf dist/capybara-$$os-$$arch.tar.gz capybara LICENSE; \
		rm -r dist/$$os-$$arch; \
	done
	cd dist && shasum -a 256 *.tar.gz > SHA256SUMS
