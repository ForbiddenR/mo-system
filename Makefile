.PHONY: build build-server build-agent run-server run-agent test vet fmt clean build-migrate migrate-status migrate-up migrate-down

build: build-server build-agent build-migrate

build-server:
	mkdir -p bin
	go build -o bin/mo-server ./cmd/server

build-agent:
	mkdir -p bin
	go build -o bin/mo-agent ./cmd/agent

run-server: build-server
	./bin/mo-server --config configs/server.yaml

run-agent: build-agent
	./bin/mo-agent --config configs/agent.yaml

test:
	go test ./...

vet:
	go vet ./...

fmt:
	go fmt ./...

clean:
	rm -f bin/mo-server bin/mo-agent bin/mo-migrate

build-migrate:
	mkdir -p bin
	go build -o bin/mo-migrate ./cmd/migrate

migrate-status: build-migrate
	./bin/mo-migrate --config configs/server.yaml status

migrate-up: build-migrate
	./bin/mo-migrate --config configs/server.yaml up

migrate-down: build-migrate
	./bin/mo-migrate --config configs/server.yaml down
