.PHONY: db-up db-down run test build

db-up:
	docker compose up -d mysql

db-down:
	docker compose down

run:
	go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

test:
	go test ./... -p 1 -count=1
