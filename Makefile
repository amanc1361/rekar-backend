.PHONY: run build tidy test test-cover migrate-up migrate-down migrate-create migrate-status \
        docker-up docker-down docker-build docker-migrate fmt lint help

# ── خواندن خودکار .env ────────────────────────────────────────────
ifneq (,$(wildcard ./.env))
    include .env
    export
endif

BINARY=bin/server
MIGRATIONS=migrations/sql

# پیش‌فرض‌ها — اگر .env تنظیم نشده باشد
DB_USER     ?= postgres
DB_PASSWORD ?= postgres
DB_HOST     ?= localhost
DB_PORT     ?= 5432
DB_NAME     ?= rekar
DB_SSLMODE  ?= disable

# ── DB URL هوشمند ─────────────────────────────────────────────────
# وقتی روی host اجرا می‌کنیم (make run, make migrate-up):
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

run: ## اجرای سرور به صورت local (نیاز به docker-up و migrate-up)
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

migrate-up: ## اجرای همه migration ها (روی host)
	migrate -path $(MIGRATIONS) -database "$(DB_URL)" up

migrate-down: ## بازگشت یک migration
	migrate -path $(MIGRATIONS) -database "$(DB_URL)" down 1

migrate-create: ## ایجاد migration جدید (NAME=...)
	migrate create -ext sql -dir $(MIGRATIONS) -seq $(NAME)

migrate-status: ## نمایش وضعیت migration
	migrate -path $(MIGRATIONS) -database "$(DB_URL)" version

docker-up: ## اجرای postgres + redis (برای dev)
	docker compose up -d postgres redis

docker-down: ## توقف همه containers
	docker compose down
docker-remove: ## توقف همه containers
	docker compose down -v	

docker-build: ## build کامل با docker
	docker compose build

docker-migrate: ## اجرای migration درون docker (وقتی app در docker اجرا می‌شود)
	docker compose --profile migrate up migrate

docker-all: ## اجرای کل stack (db + redis + app)
	docker compose up -d
