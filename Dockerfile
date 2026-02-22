# --- UI build ---
FROM node:20-alpine AS ui-builder
WORKDIR /ui
COPY ui/package.json ui/package-lock.json ./
RUN npm ci
COPY ui/ ./
RUN npm run build

# --- Go build ---
FROM golang:1.24-alpine AS builder

RUN apk add --no-cache gcc musl-dev

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=ui-builder /ui/dist ./internal/uiassets/dist

# Build all service binaries
RUN CGO_ENABLED=1 go build -o /bin/admin   ./cmd/admin
RUN CGO_ENABLED=1 go build -o /bin/ingest  ./cmd/ingest
RUN CGO_ENABLED=1 go build -o /bin/delivery ./cmd/delivery

# Build E2E test binary (no CGO needed — tests are pure Go)
RUN CGO_ENABLED=0 go test -c -tags=e2e -o /bin/e2e-tests ./tests/e2e/

# --- Admin ---
FROM alpine:3.20 AS admin
RUN apk add --no-cache curl
COPY --from=builder /bin/admin /usr/local/bin/admin
ENTRYPOINT ["admin"]

# --- Ingest ---
FROM alpine:3.20 AS ingest
RUN apk add --no-cache curl
COPY --from=builder /bin/ingest /usr/local/bin/ingest
ENTRYPOINT ["ingest"]

# --- Delivery ---
FROM alpine:3.20 AS delivery
RUN apk add --no-cache curl
COPY --from=builder /bin/delivery /usr/local/bin/delivery
ENTRYPOINT ["delivery"]

# --- Test Runner ---
FROM alpine:3.20 AS test-runner
COPY --from=builder /bin/e2e-tests /usr/local/bin/e2e-tests
ENTRYPOINT ["e2e-tests"]
CMD ["-test.v", "-test.count=1", "-test.timeout=300s"]
