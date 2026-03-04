APP := pixdex
BUILD := build

.PHONY: all clean build-linux build-macos build-windows

all: build-linux build-macos build-windows

build-linux:
	mkdir -p $(BUILD)
	GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o $(BUILD)/$(APP)-linux-amd64 ./cmd/$(APP)

build-macos:
	mkdir -p $(BUILD)
	GOOS=darwin GOARCH=amd64 go build -ldflags "-s -w" -o $(BUILD)/$(APP)-darwin-amd64 ./cmd/$(APP)
	GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w" -o $(BUILD)/$(APP)-darwin-arm64 ./cmd/$(APP)

build-windows:
	mkdir -p $(BUILD)
	GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o $(BUILD)/$(APP)-windows-amd64.exe ./cmd/$(APP)

clean:
	rm -rf $(BUILD)
