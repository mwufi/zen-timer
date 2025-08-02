.PHONY: build run install clean test

# Build the timer binary
build:
	go build -o timer main.go

# Build the MCP server
build-mcp:
	go build -o zen-timer-mcp mcp/server.go

# Run the timer
run:
	go run main.go

# Install the timer to GOPATH/bin
install:
	go install

# Clean build artifacts
clean:
	rm -f timer zen-timer-mcp

# Run tests
test:
	go test ./...

# Download dependencies
deps:
	go mod download
	go mod tidy

# Build for all platforms
build-all:
	GOOS=darwin GOARCH=amd64 go build -o timer-darwin-amd64 main.go
	GOOS=darwin GOARCH=arm64 go build -o timer-darwin-arm64 main.go
	GOOS=linux GOARCH=amd64 go build -o timer-linux-amd64 main.go
	GOOS=windows GOARCH=amd64 go build -o timer-windows-amd64.exe main.go