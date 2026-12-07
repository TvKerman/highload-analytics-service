GO ?= go
APP := highload-service

.PHONY: all fmt test vet quality build run docker-build compose-up compose-down

all: fmt vet test quality build

fmt:
	$(GO) fmt ./...

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

quality:
	mkdir -p artifacts/quality
	$(GO) run ./cmd/qualitycheck -output artifacts/quality/synthetic.json

build:
	mkdir -p bin
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o bin/server ./cmd/server
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o bin/qualitycheck ./cmd/qualitycheck

run:
	REDIS_ENABLED=false $(GO) run ./cmd/server

docker-build:
	docker build -t $(APP):local .
	docker image inspect $(APP):local --format='Image size: {{.Size}} bytes'

compose-up:
	docker compose up --build -d

compose-down:
	docker compose down
