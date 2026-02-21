FROM golang:1.24-alpine AS builder

RUN apk add --no-cache gcc musl-dev

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build all service binaries
RUN CGO_ENABLED=1 go build -o /bin/admin   ./cmd/admin
RUN CGO_ENABLED=1 go build -o /bin/ingest  ./cmd/ingest
# delivery cmd may not exist yet; build only if main.go is present
RUN if [ -f cmd/delivery/main.go ]; then \
      CGO_ENABLED=1 go build -o /bin/delivery ./cmd/delivery; \
    else \
      echo "delivery main.go not found, skipping"; \
    fi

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
# Copy delivery binary if it was built; otherwise provide a placeholder that exits cleanly
COPY --from=builder /bin/deliver* /usr/local/bin/
RUN if [ ! -f /usr/local/bin/delivery ]; then \
      printf '#!/bin/sh\necho "delivery service not yet built"\nsleep infinity\n' > /usr/local/bin/delivery && \
      chmod +x /usr/local/bin/delivery; \
    fi
ENTRYPOINT ["delivery"]
