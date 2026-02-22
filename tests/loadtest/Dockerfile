FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /bin/loadgen ./tests/loadtest/cmd/loadgen/

FROM alpine:3.20
RUN apk add --no-cache bash curl
COPY --from=builder /bin/loadgen /usr/local/bin/loadgen
COPY tests/loadtest/scenarios /scenarios
WORKDIR /scenarios
ENTRYPOINT ["bash"]
