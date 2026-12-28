FROM golang:1.26.10-bookworm AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -mod=readonly -trimpath -o /starry .

FROM debian:bookworm-slim AS api
ENV STARRY_RESEARCH_ONLY=1
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates tzdata wget
COPY --from=go-build /starry /usr/local/bin/starry
WORKDIR /app
ENTRYPOINT ["/usr/local/bin/starry"]

FROM node:22-bookworm-slim AS ui-build
WORKDIR /src
COPY web/package*.json ./
RUN npm ci --ignore-scripts --legacy-peer-deps --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM caddy:2-alpine AS web
COPY --from=ui-build /src/dist /srv
COPY LICENSE /srv/LICENSE.txt
COPY deploy/starry/Caddyfile /etc/caddy/Caddyfile

# Reuse the Vite plugin's four fixed feeds directly; no production Vite server.
FROM node:22-alpine AS pulse
RUN apk add --no-cache curl ca-certificates
WORKDIR /app
COPY web/publicFeeds.ts deploy/starry/pulse.mjs ./
USER node
CMD ["node", "--experimental-strip-types", "pulse.mjs"]
