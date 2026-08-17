# Build stage — uses a pinned Go 1.26 image (no "latest").
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/gridops .

# Verify stage — runs the same checks the project runs on a workstation, inside
# the build image. It is a separate target and is deliberately NOT on the default
# build path: "docker build ." produces the runtime image only.
FROM builder AS verify
ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    TZ=UTC
RUN test -z "$(gofmt -l .)"
RUN go vet ./...
RUN go test -timeout=120s -count=1 ./...

# Runtime stage — minimal Alpine with only the binary and config.
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /out/gridops /usr/local/bin/gridops
COPY config.json /etc/gridops/config.json

# The service persists its snapshot under /var/lib/gridops and runs unprivileged.
RUN addgroup -S gridops && adduser -S -G gridops gridops \
    && mkdir -p /var/lib/gridops && chown -R gridops:gridops /var/lib/gridops

ENV GRIDOPS_STORE_PATH=/var/lib/gridops/state.json

EXPOSE 53702

USER gridops:gridops

ENTRYPOINT ["gridops"]
CMD ["-config", "/etc/gridops/config.json"]
