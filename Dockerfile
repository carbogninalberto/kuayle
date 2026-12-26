# Stage 1: Build UI
FROM node:22-alpine AS ui-builder
WORKDIR /app
COPY UI/package*.json ./
RUN npm ci
COPY UI/ .
ARG NODE_OPTIONS=--max-old-space-size=8192
RUN npm run build

# Stage 2: Build Caddy from source with patched Go
FROM golang:1.26.12-alpine AS caddy-builder
ARG SECURITY_REFRESH=initial
RUN apk add --no-cache git
RUN go install github.com/caddyserver/xcaddy/cmd/xcaddy@v0.4.6
RUN xcaddy build v2.11.4 --with google.golang.org/grpc@v1.83.2 --replace github.com/klauspost/compress=github.com/klauspost/compress@v1.20.2 \
    --replace github.com/go-chi/chi/v5=github.com/go-chi/chi/v5@v5.3.0 \
    --replace github.com/grpc-ecosystem/grpc-gateway/v2=github.com/grpc-ecosystem/grpc-gateway/v2@v2.29.0 \
    --replace golang.org/x/text=golang.org/x/text@v0.44.0 \
    --replace golang.org/x/net=golang.org/x/net@v0.64.0 \
    --replace golang.org/x/crypto=golang.org/x/crypto@v0.60.0 \
    --replace github.com/go-jose/go-jose/v4=github.com/go-jose/go-jose/v4@v4.1.6

# Stage 3: Build backend
FROM golang:1.26.12-alpine AS be-builder
WORKDIR /app
COPY BE/go.mod BE/go.sum ./
RUN go mod download
COPY BE/ .
# The release shown by the assistant and stamped from the UI package version.
COPY UI/package.json /tmp/ui-package.json
RUN VERSION=$(sed -n 's/^[[:space:]]*"version": "\([^"]*\)".*/\1/p' /tmp/ui-package.json | head -1) && \
    CGO_ENABLED=0 go build -ldflags "-X github.com/kuayle/kuayle-backend/internal/buildinfo.Version=${VERSION}" -o server ./cmd/server

# Stage 4: Final image
FROM --platform=$BUILDPLATFORM alpine:3.23 AS codex-login
ARG TARGETARCH
COPY BE/scripts/install-codex-login.sh /tmp/install-codex-login.sh
RUN apk add --no-cache openssl && sh /tmp/install-codex-login.sh "$TARGETARCH"

FROM alpine:3.23
COPY --from=codex-login /usr/local/bin/codex /usr/local/bin/codex
RUN codex --version
ARG SECURITY_REFRESH=initial
RUN apk update && apk upgrade --no-cache && apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=caddy-builder /go/caddy /usr/bin/caddy
COPY --from=be-builder /app/server .
COPY --from=be-builder /app/migrations ./migrations
COPY --from=ui-builder /app/build /srv
RUN mkdir -p /app/uploads

COPY <<'EOF' /etc/caddy/Caddyfile
:3000 {
	header {
		X-Content-Type-Options nosniff
		X-Frame-Options DENY
		Referrer-Policy strict-origin-when-cross-origin
	}

	handle /api/* {
		reverse_proxy localhost:8080
	}

	@mcp {
		path /mcp
		not header Accept *text/html*
	}
	handle @mcp {
		reverse_proxy localhost:8080
	}

	handle /uploads/* {
		reverse_proxy localhost:8080
	}

	handle /health {
		reverse_proxy localhost:8080
	}

	handle /ready {
		reverse_proxy localhost:8080
	}

	# Keep the SPA rewrite inside the fallback, after backend routing.
	handle {
		root * /srv
		try_files {path} /index.html
		file_server
	}
}
EOF

COPY <<'ENTRY' /app/entrypoint.sh
#!/bin/sh
./server &
exec caddy run --config /etc/caddy/Caddyfile --adapter caddyfile
ENTRY
RUN chmod +x /app/entrypoint.sh

EXPOSE 3000
CMD ["/app/entrypoint.sh"]
