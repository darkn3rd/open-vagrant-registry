.PHONY: all ui build test run dev clean

BIN := bin/ovr$(if $(filter Windows_NT,$(OS)),.exe,)

all: ui build

ui:
	cd ui && npm ci && npm run build

build:
	go build -trimpath -ldflags "-s -w" -o $(BIN) ./cmd/ovr

test:
	go vet ./...
	go test ./...

run: build
	$(BIN) serve

# Backend on :8080 plus Vite with hot reload on :5173.
dev:
	cd ui && npm run dev

clean:
	rm -rf bin ui/node_modules
	find internal/web/dist -mindepth 1 ! -name .gitkeep -delete
