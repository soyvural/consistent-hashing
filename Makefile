.PHONY: test test-race test-catastrophic demo cover lint clean

test:
	go test ./pkg/...

test-race:
	go test -race ./pkg/...

test-catastrophic:
	go test -tags=integration -race -v -count=1 ./test/...

test-all: test-race test-catastrophic

demo:
	go run cmd/demo/main.go

cover:
	go test -coverprofile=cover.out ./pkg/...
	go tool cover -html=cover.out -o coverage.html
	@echo "Coverage report: coverage.html"

lint:
	golangci-lint run ./...

clean:
	rm -f cover.out coverage.html
	rm -rf bin/
