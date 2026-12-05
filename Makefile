.PHONY: build web web-check test

build: web
	go build -o bin/nsop ./cmd/nsop

web:
	cd web && npm install && npm run build

web-check:
	cd web && npm run check && npm run lint && npm test

test:
	go test ./...
