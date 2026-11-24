# Catatan: baris perintah di bawah target WAJIB diawali TAB, bukan spasi.
.PHONY: up down logs ps tidy test test-race run-user run-catalog run-gateway

up:            ## jalankan semua container
	docker compose up -d --build

down:          ## matikan semua container
	docker compose down

logs:          ## ikuti log semua container
	docker compose logs -f --tail=100

ps:
	docker compose ps

tidy:
	go mod tidy

test:
	go test ./...

test-race:
	go test -race ./...

run-user:
	go run ./services/user-service/cmd

run-catalog:
	go run ./services/catalog-service/cmd

run-gateway:
	go run ./services/api-gateway/cmd
