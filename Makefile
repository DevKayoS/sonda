.PHONY: build install test

build:
	go build -o sonda .

install:
	go build -o $(HOME)/.local/bin/sonda .

test:
	go test -race -cover ./...
