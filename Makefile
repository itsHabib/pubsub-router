.PHONY: ui-build build test lint up down \
        loadtest-smoke loadtest-steady loadtest-soak loadtest-all loadtest-build

COMPOSE := docker compose -f deployments/docker-compose.yml --profile e2e --profile observability --profile loadtest
LOADTEST := $(COMPOSE) run --rm --no-deps loadtest

ui-build:
	cd ui && npm install && npm run build
	rm -rf internal/uiassets/dist
	cp -r ui/dist internal/uiassets/dist

build: ui-build
	go build ./cmd/admin/...
	go build ./cmd/ingest/...
	go build ./cmd/delivery/...

up:
	docker compose -f deployments/docker-compose.yml --profile e2e --profile observability up --build

down:
	docker compose -f deployments/docker-compose.yml --profile e2e --profile observability down

test:
	go test ./...

lint:
	go vet ./...

# Load test targets — stack must be running (make up)
loadtest-build:
	$(COMPOSE) build loadtest

loadtest-smoke: loadtest-build
	$(LOADTEST) smoke.sh

loadtest-steady: loadtest-build
	$(LOADTEST) steady.sh

loadtest-soak: loadtest-build
	$(LOADTEST) soak.sh

loadtest-all: loadtest-build
	$(LOADTEST) all.sh
