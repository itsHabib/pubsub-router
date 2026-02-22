.PHONY: ui-build build test lint

ui-build:
	cd ui && npm install && npm run build
	rm -rf internal/uiassets/dist
	cp -r ui/dist internal/uiassets/dist

build: ui-build
	go build ./cmd/admin/...
	go build ./cmd/ingest/...
	go build ./cmd/delivery/...

test:
	go test ./...

lint:
	go vet ./...
