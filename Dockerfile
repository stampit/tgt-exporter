# syntax=docker/dockerfile:1

FROM golang:1.21-alpine AS build

WORKDIR /build

COPY go.mod ./
COPY go.sum ./
RUN go mod download

COPY *.go ./

RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /tgt_exporter

# Deploy container
FROM ubuntu:22.04

ENV DEBIAN_FRONTEND noninteractive

RUN /bin/true \
    && apt-get update \
    && apt-get install --no-install-recommends -y tgt=1:1.0.80-1ubuntu2 \
    && rm -rf /var/lib/apt/lists/* /var/log/dpkg* /var/log/apt/* /var/cache/apt/*

COPY --from=build /tgt_exporter /usr/local/bin/tgt_exporter

ENTRYPOINT ["/usr/local/bin/tgt_exporter"]
