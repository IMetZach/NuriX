APP := nurix
MODULE := gitlab.com/nurinet/nurix
VERSION := $(shell cat VERSION)
LDFLAGS := -X $(MODULE)/internal/app.version=$(VERSION)
CMD := ./cmd/nurix

.PHONY: build run test test-integration lint tidy clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(APP) $(CMD)
	cp VERSION bin/VERSION

run: build
	./bin/$(APP)

test:
	go test ./...

test-integration:
	go test -tags=integration -count=1 ./test/integration/...

lint:
	@command -v golangci-lint >/dev/null 2>&1 && golangci-lint run ./... || go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf bin
