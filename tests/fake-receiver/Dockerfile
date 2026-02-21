FROM golang:1.24-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /bin/fake-receiver ./tests/fake-receiver/cmd

FROM alpine:3.20
RUN apk add --no-cache curl
COPY --from=builder /bin/fake-receiver /usr/local/bin/fake-receiver
ENTRYPOINT ["fake-receiver"]
