.PHONY: build proto test run
build:
	go build -o bin/goboeing ./cmd/goboeing
	go build -o bin/goboeing-say ./cmd/goboeing-say
proto:
	PATH="$$PATH:$$(go env GOPATH)/bin" buf generate
test:
	go vet ./... && go test ./...
run: build
	./bin/goboeing -models models
