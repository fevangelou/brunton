BINARY := brunton

.PHONY: build test install clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY) .

test:
	go vet .
	go test .

install: build
	mkdir -p $(HOME)/.local/bin
	ln -sf $(CURDIR)/$(BINARY) $(HOME)/.local/bin/$(BINARY)

clean:
	rm -f $(BINARY)
