.PHONY: run build tidy test test-cover \
        docker-up docker-down docker-build fmt lint help new-migration

# ── خواندن خودکار .env ────────────────────────────────────────────
ifneq (,$(wildcard ./.env))
    include .env
    export
endif

BINARY=bin/server

# پیش‌فرض‌ها — اگر .env تنظیم نشده باشد
DB_USER     ?= postgres
DB_PASSWORD ?= postgres
DB_HOST     ?= localhost
DB_PORT     ?= 5432
DB_NAME     ?= rekar
DB_SSLMODE  ?= disable

# ── DB URL هوشمند ─────────────────────────────────────────────────
# وقتی روی host اجرا می‌کنیم (make run):
#   DB_HOST=postgres از .env یعنی نام سرویس داخل docker network
#   ولی host به آن دسترسی ندارد — باید localhost استفاده کنیم
# پس اگر DB_HOST=postgres یا redis بود، به localhost عوض می‌کنیم
ifeq ($(DB_HOST),postgres)
    DB_HOST_RESOLVED := localhost
else
    DB_HOST_RESOLVED := $(DB_HOST)
endif

ifeq ($(REDIS_HOST),redis)
    REDIS_HOST_RESOLVED := localhost
else
    REDIS_HOST_RESOLVED := $(REDIS_HOST)
endif

DB_URL=postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST_RESOLVED):$(DB_PORT)/$(DB_NAME)?sslmode=$(DB_SSLMODE)

help: ## نمایش راهنما
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

run: ## اجرای سرور به صورت local (نیاز به docker-up؛ migrationها خودکار)
	@DB_HOST=$(DB_HOST_RESOLVED) REDIS_HOST=$(REDIS_HOST_RESOLVED) go run ./cmd/server/main.go

build: ## build باینری
	go build -o $(BINARY) ./cmd/server/main.go

tidy: ## مرتب کردن go.mod
	go mod tidy

test: ## اجرای تست‌ها
	go test -v -race ./...

test-cover: ## تست با coverage
	go test -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

fmt: ## فرمت کد
	go fmt ./...

lint: ## بررسی کد (نیاز به golangci-lint)
	golangci-lint run ./...




docker-up: ## اجرای postgres + redis (برای dev)
	docker compose up -d postgres redis

docker-down: ## توقف همه containers
	docker compose down
docker-remove: ## توقف همه containers
	docker compose down -v	

docker-build: ## build کامل با docker
	docker compose build


docker-all: ## اجرای کل stack (db + redis + app)
	docker compose up -d

new-migration: ## فایل migration تازه (NAME=...)؛ برنامه هنگام شروع خودش اجرایش می‌کند
	@n=$$(ls migrations/sql | sed -nE 's/^0*([0-9]+)_.*/\1/p' | sort -n | tail -1); \
	[ "$${n:-0}" -gt 105 ] || n=105; \
	f=migrations/sql/$$(printf '%06d' $$((n + 1)))_$(NAME).up.sql; touch $$f; echo "ساخته شد: $$f"