export PATH := $(PATH):$(shell go env GOPATH)/bin
export GO111MODULE=on

BINARY      := frpc-txtdomain
PKG         := ./cmd/frpc-txtdomain
LDFLAGS     := -s -w
NOWEB_TAG   := noweb

.PHONY: all build test vet fmt clean

all: build

build:
	CGO_ENABLED=0 go build -tags $(NOWEB_TAG) -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(PKG)

test:
	go test -tags $(NOWEB_TAG) ./...

vet:
	go vet -tags $(NOWEB_TAG) ./...

fmt:
	go fmt ./...

clean:
	rm -rf bin/
