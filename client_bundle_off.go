//go:build !withclient

package main

// 没有内置客户端时为空，/download/windows 会返回提示页面。
var windowsClient []byte
