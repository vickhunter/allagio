#!/usr/bin/env bash
# For machines that reach the internet through a proxy with its own certificate
# and cannot reach the Alpine package server. Dockerfile.mvp stays unchanged:
# two of its base images are replaced. Prints the options for docker build.
set -euo pipefail

: "${HTTPS_PROXY:?set HTTPS_PROXY to the proxy}"
: "${SSL_CERT_FILE:?set SSL_CERT_FILE to the certificate bundle of the proxy}"

context="$(mktemp -d)"
trap 'rm -rf "$context"' EXIT
cp "$SSL_CERT_FILE" "$context/ca.crt"

docker build -q --network host -t allagio-check-node -f - "$context" >/dev/null <<'IMAGE'
FROM ubuntu:24.04
RUN apt-get update && apt-get install -y zip && ln -s /bin/true /usr/local/sbin/apk
COPY --from=node:20 /usr/local /usr/local
IMAGE

docker build -q -t allagio-check-go -f - "$context" >/dev/null <<'IMAGE'
FROM golang:1.23
COPY ca.crt /etc/ssl/certs/ca-certificates.crt
IMAGE

echo "--network host --build-arg HTTPS_PROXY=$HTTPS_PROXY" \
  "--build-context node:20-alpine=docker-image://allagio-check-node" \
  "--build-context golang:1.23=docker-image://allagio-check-go"
