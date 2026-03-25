run:
	go run ./cmd

test:
	go test ./... -v
	
tidy:
	go mod tidy

build:
	go build -o app ./cmd

lint:
	golangci-lint run