FROM golang:1.23 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
# GIT_COMMIT is the build-time SHA. RENDER_GIT_COMMIT and
# RAILWAY_GIT_COMMIT_SHA still win at runtime when the host sets them.
ARG GIT_COMMIT=unknown
RUN go build -ldflags "-X allagio-api/internal/version.commit=${GIT_COMMIT}" -o /bin/allagio ./cmd/server

FROM ubuntu:24.04
RUN apt-get update && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/* \
 && groupadd -r app && useradd -r -g app -u 10001 app
COPY --from=build /bin/allagio /bin/allagio
# Railway services started with the old /bin/affilio command keep working.
RUN ln -s /bin/allagio /bin/affilio
LABEL org.opencontainers.image.title="Allagio" \
      org.opencontainers.image.description="Your agent finds a sponsor for your post; you approve it. MCP server, test mode." \
      org.opencontainers.image.source="https://github.com/vickhunter/allagio" \
      org.opencontainers.image.url="https://allagio.dev" \
      org.opencontainers.image.licenses="Apache-2.0"
USER app
EXPOSE 8080
CMD ["/bin/allagio"]
