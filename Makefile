.PHONY: ui-build build test lint up down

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
