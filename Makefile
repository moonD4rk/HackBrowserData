GO     ?= go
GOEXE  ?= hack-browser-data
GOLANGCI_LINT ?= golangci-lint

include internal/abe/native/Makefile.frag

.PHONY: build build-windows clean lint lint-darwin lint-linux lint-windows

build:
	$(GO) build -o $(GOEXE) ./cmd/hack-browser-data

# Make sets these in the recipe environment on both POSIX and native Windows
# GNU Make, so we do not need a cmd.exe vs sh branch for build-windows.
build-windows: export GOOS := windows
build-windows: export GOARCH := amd64
build-windows: export CGO_ENABLED := 0
build-windows: $(ABE_BIN)
	$(GO) build -tags abe_embed -trimpath -ldflags="-s -w" -o $(GOEXE).exe ./cmd/hack-browser-data

# golangci-lint reads only the files the running GOOS builds, so each OS gets its own pass.
lint: lint-darwin lint-linux lint-windows

lint-darwin lint-linux lint-windows: export GOOS = $(subst lint-,,$@)
# The ABE injector's tests build for windows/amd64 only, the architecture CI lints Windows on.
lint-windows: export GOARCH := amd64
lint-darwin lint-linux lint-windows:
	$(GOLANGCI_LINT) run ./...

clean: payload-clean
	rm -f $(GOEXE) $(GOEXE).exe
