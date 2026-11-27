# Two images from one file: `--target hub` (pkg.bar/nuggets) and `--target worker` (pkg.bar/nuggets-worker).

FROM node:22-slim AS web
RUN npm install -g pnpm@12.23.0
WORKDIR /web
COPY cmd/web/package.json cmd/web/pnpm-lock.yaml cmd/web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY cmd/web/ ./
# tests gate the image: a failing test fails the build, so nothing is pushed
RUN pnpm test
RUN pnpm build

FROM golang:1.27-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# kopia too, so its wrapper tests run against the real binary instead of skipping
COPY --from=kopia/kopia:0.23.1 /usr/bin/kopia /usr/local/bin/kopia
RUN CGO_ENABLED=0 go test ./...
# CI passes a date version like 2026.11-3 (see internal/version); hub and worker from one commit match
ARG VERSION=dev
# pocketbase's sqlite driver is pure Go, so both binaries are static
RUN ldflags="-s -w -X pkg.bar/nuggets/internal/version.Version=$VERSION" \
 && CGO_ENABLED=0 go build -trimpath -ldflags="$ldflags" -o /out/nuggets ./cmd/nuggets \
 && CGO_ENABLED=0 go build -trimpath -ldflags="$ldflags" -o /out/worker ./cmd/worker

FROM alpine:3.22 AS hub
RUN apk add --no-cache ca-certificates
COPY --from=go /out/nuggets /usr/local/bin/nuggets
COPY --from=web /web/build /app/web
VOLUME /pb_data
EXPOSE 8090
ENTRYPOINT ["nuggets", "--dir=/pb_data", "--publicDir=/app/web"]
CMD ["serve", "--http=0.0.0.0:8090"]

# alpine, not scratch: plans' before/after commands run through `sh -c`
FROM alpine:3.22 AS worker
RUN apk add --no-cache ca-certificates
COPY --from=kopia/kopia:0.23.1 /usr/bin/kopia /usr/local/bin/kopia
COPY --from=go /out/worker /usr/local/bin/worker
ENV STATE_DIR=/state KOPIA_CHECK_FOR_UPDATES=false
VOLUME /state
ENTRYPOINT ["worker"]
