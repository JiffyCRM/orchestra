FROM golang:1.26.11-alpine AS build

ARG VERSION=dev

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN mkdir -p /out \
    && CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X github.com/JiffyCRM/orchestra/internal/version.Version=${VERSION}" \
    -o /out/orchestra ./cmd/server

FROM alpine:3.22

RUN addgroup -S orchestra \
    && adduser -S -G orchestra orchestra

COPY --from=build /out/orchestra /usr/local/bin/orchestra

USER orchestra
EXPOSE 50061
ENTRYPOINT ["/usr/local/bin/orchestra"]
