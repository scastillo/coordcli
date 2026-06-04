BIN     := coord
INSTALL := /opt/homebrew/bin/coord
GO      := GOTOOLCHAIN=auto GOFLAGS= go

.PHONY: build test vet verify install clean

build:
	$(GO) build -o $(BIN) .

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

verify: vet test build

install: build
	cp $(BIN) $(INSTALL)

clean:
	rm -f $(BIN)
