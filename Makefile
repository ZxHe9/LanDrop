GO ?= go
VERSION := 1.0.0
LDFLAGS := -s -w

.PHONY: all windows linux run clean check

all: linux

# 1) 先编 Windows 客户端，2) 再把它嵌进 Linux 主程序，实现「在 Ubuntu 上下载 Windows 版」
windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/LanDrop.exe .
	@mkdir -p client && cp dist/LanDrop.exe client/LanDrop.exe

linux: windows
	CGO_ENABLED=0 $(GO) build -tags withclient -trimpath -ldflags "$(LDFLAGS)" -o dist/landrop .

# 不内置 Windows 客户端的精简版（体积约 7.5 MB）
slim:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/landrop .

run:
	./dist/landrop

check:
	gofmt -l .
	$(GO) vet ./...

clean:
	rm -rf dist client/LanDrop.exe
