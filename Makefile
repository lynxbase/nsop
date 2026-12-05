.PHONY: build web test

build: web
	go build -o bin/nsop ./cmd/nsop

web:
	cd web && npm install && npm run build

test:
	go test ./...
