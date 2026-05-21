ARG GO_VERSION=1.25.5
ARG ALPINE_VERSION=3.20
ARG GOPROXY=https://proxy.golang.org|https://goproxy.io|https://goproxy.cn|direct

# Build stage
FROM golang:${GO_VERSION} AS builder

WORKDIR /src

ARG GOPROXY
ENV GOPROXY=${GOPROXY}

COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
COPY internal ./internal
COPY migrations ./migrations
COPY pkg ./pkg

RUN CGO_ENABLED=0 GOOS=linux go build \
      -trimpath \
      -ldflags="-w -s" \
      -o /out/server \
      .

# Runtime stage
FROM alpine:${ALPINE_VERSION}

RUN apk add --no-cache ca-certificates tzdata && \
    cp /usr/share/zoneinfo/Asia/Tehran /etc/localtime && \
    echo "Asia/Tehran" > /etc/timezone && \
    addgroup -S app && adduser -S -G app app

WORKDIR /app

COPY --from=builder /out/server /app/server
COPY migrations ./migrations

USER app

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/api/v1/health || exit 1

ENTRYPOINT ["/app/server"]
