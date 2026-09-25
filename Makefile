APP := nurix
MODULE := gitlab.com/nurinet/nurix
CMD := ./cmd/nurix

.PHONY: build run test lint tidy clean

build:
	go build -o bin/$(APP) $(CMD)

run: build
	./bin/$(APP)

test:
	go test ./...

lint:
	@command -v golangci-lint >/dev/null 2>&1 && golangci-lint run ./... || go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf bin
