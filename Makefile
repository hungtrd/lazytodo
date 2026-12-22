VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X go.hung.rocks/lazytodo/internal/cli.version=$(VERSION)

run:
	go run .

ui:
	go run . --ui

build:
	go build -ldflags "$(LDFLAGS)" -o lazytodo .

test:
	go test ./... -cover

install:
	go install -ldflags "$(LDFLAGS)" .
