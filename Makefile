.PHONY: dev test check fmt build hooks

dev:
	go tool mygo dev

fmt:
	./tools/gofmt -w .

hooks:
	git config --local core.hooksPath .githooks

test:
	CGO_ENABLED=0 go test -count=1 ./...

check:
	./tools/gofmt --check .
	go run ./tools/ci version
	go mod verify
	go vet ./...
	go tool mygo vet .
	CGO_ENABLED=0 go test -count=1 ./...
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build ./...
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build ./...
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...

build:
	CGO_ENABLED=0 go tool mygo build
