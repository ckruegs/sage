.PHONY: help build run test clean deps create-admin docker-up docker-down

help:
	@echo "Sage TLS Scanner - Available Commands"
	@echo ""
	@echo "  make deps          Install Go dependencies"
	@echo "  make build         Build the binary to bin/sage.exe"
	@echo "  make run           Run the application"
	@echo "  make test          Run tests"
	@echo "  make clean         Clean build artifacts"
	@echo "  make create-admin  Create the initial admin user"
	@echo "  make docker-up     Start MongoDB + Redis via Docker Compose"
	@echo "  make docker-down   Stop Docker Compose stack"

deps:
	go mod download
	go mod tidy

build:
	go build -o bin/sage.exe cmd/scanner/main.go

run:
	go run cmd/scanner/main.go

test:
	go test -v ./...

clean:
	rm -rf bin/
	go clean

create-admin:
	go run scripts/create_admin.go

docker-up:
	docker-compose up -d

docker-down:
	docker-compose down

format:
	go fmt ./...
