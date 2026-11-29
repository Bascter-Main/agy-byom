BINARY := agy-byom
DIST_DIR := dist

.PHONY: all build test clean cross install-local setup

all: test build

test:
	go test -v -race ./...

setup:
	bash ./install.sh

build:
	go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/agy-byom

install-local: build
	mkdir -p ~/.local/bin
	install -m 755 $(BINARY) ~/.local/bin/$(BINARY)
	@echo "Installed to ~/.local/bin/$(BINARY)"

cross:
	mkdir -p $(DIST_DIR)
	GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST_DIR)/$(BINARY)-linux-amd64   ./cmd/agy-byom
	GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o $(DIST_DIR)/$(BINARY)-linux-arm64   ./cmd/agy-byom
	GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o $(DIST_DIR)/$(BINARY)-darwin-arm64  ./cmd/agy-byom
	GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST_DIR)/$(BINARY)-darwin-amd64  ./cmd/agy-byom
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST_DIR)/$(BINARY)-windows-amd64.exe ./cmd/agy-byom
	@ls -lh $(DIST_DIR)

clean:
	rm -rf $(BINARY) $(DIST_DIR)
