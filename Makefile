BINARY := brunton

.PHONY: build test install dist clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY) .

test:
	go vet .
	go test .
	python3 tests/build-site.py --check

install: build
	mkdir -p $(HOME)/.local/bin
	ln -sf $(CURDIR)/$(BINARY) $(HOME)/.local/bin/$(BINARY)

# Release files, as published on GitHub (also used by .github/workflows/release.yml)
dist:
	rm -rf dist && mkdir dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/$(BINARY)-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/$(BINARY)-linux-arm64 .
	cd dist && sha256sum $(BINARY)-* > SHA256SUMS

clean:
	rm -rf dist
	rm -f $(BINARY)
