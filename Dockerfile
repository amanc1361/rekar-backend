# ─── Build stage ────────────────────────────────────────────────────
FROM golang:1.25.5-alpine AS builder

WORKDIR /build

# نصب dependencies سیستمی
RUN apk add --no-cache ca-certificates git

# تنظیم Go proxy. پیش‌فرض روی proxy های جایگزین است تا build روی سرور
# ایران هم کار کند؛ روی رانر GitHub با build-arg به proxy.golang.org سوییچ
# می‌شود که هم سریع‌تر است و هم checksum را تایید می‌کند.
ARG GOPROXY=https://goproxy.io,https://goproxy.cn,direct
ARG GOSUMDB=off
ENV GOPROXY=$GOPROXY
ENV GOSUMDB=$GOSUMDB

# دانلود dependencies
COPY go.mod go.sum* ./
RUN go mod download

# کپی سورس و build
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-w -s" \
    -o /build/server \
    ./cmd/server/main.go

# ─── Runtime stage ──────────────────────────────────────────────────
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata && \
    cp /usr/share/zoneinfo/Asia/Tehran /etc/localtime && \
    echo "Asia/Tehran" > /etc/timezone && \
    addgroup -S app && adduser -S -G app app

WORKDIR /app

COPY --from=builder /build/server /app/server
COPY --from=builder /build/migrations /app/migrations

USER app

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/api/v1/health || exit 1

ENTRYPOINT ["/app/server"]
