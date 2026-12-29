.PHONY: build-server run-server test vet fmt clean

build-server:
	mkdir -p bin
	go build -o bin/mo-server ./cmd/server

run-server: build-server
	./bin/mo-server --config configs/server.yaml

test:
	go test ./...

vet:
	go vet ./...

fmt:
	go fmt ./...

clean:
	rm -f bin/mo-server
