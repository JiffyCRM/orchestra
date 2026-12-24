.PHONY: generate test run build docker-build version

VERSION ?= $(shell cat VERSION)
LDFLAGS := -X github.com/JiffyCRM/orchestra/internal/version.Version=$(VERSION)
USER_ADDR ?= localhost:50053
MEMBERSHIP_ADDR ?= localhost:50052
ENTITY_ADDR ?= localhost:50054
RECORD_ADDR ?= localhost:50055

generate:
	./scripts/generate.sh

test:
	go test ./...

run:
	USER_ADDR="$(USER_ADDR)" MEMBERSHIP_ADDR="$(MEMBERSHIP_ADDR)" ENTITY_ADDR="$(ENTITY_ADDR)" go run -ldflags "$(LDFLAGS)" ./cmd/server

build:
	go build -ldflags "$(LDFLAGS)" -o bin/orchestra ./cmd/server

docker-build:
	docker build --build-arg VERSION="$(VERSION)" -t orchestra:$(VERSION) .

version:
	@echo "$(VERSION)"
