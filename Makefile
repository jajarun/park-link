.PHONY: db-up db-down run run-env build test

db-up:
	docker compose up -d mysql

db-down:
	docker compose down

# 直接启动，需要调用者自己 export 环境变量（或用 run-env）。
run:
	go run ./cmd/server

# 自动加载 .env 后启动；.env 不存在时会从 .env.example 复制一份。
run-env:
	@if [ ! -f .env ]; then echo "no .env; copying .env.example -> .env"; cp .env.example .env; fi
	@set -a; . ./.env; set +a; go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

test:
	go test ./... -p 1 -count=1
