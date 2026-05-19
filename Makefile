SHELL := /bin/bash

APP := stockagent
BIN := bin/$(APP)
PKG := ./cmd/stockagent
GO  ?= go

.PHONY: all build run once ask test tidy clean fmt vet

all: build

build:
	@mkdir -p bin
	$(GO) build -trimpath -ldflags "-s -w" -o $(BIN) $(PKG)

run: build
	./$(BIN) -config configs/config.yaml

once: build
	./$(BIN) -config configs/config.yaml -mode once -codes "$(CODES)" -scene "$(SCENE)"

ask: build
	./$(BIN) -config configs/config.yaml -mode ask -prompt "$(PROMPT)"

test:
	$(GO) test ./...

tidy:
	$(GO) mod tidy

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

clean:
	rm -rf bin data/stock.db
