package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func itoa(n int) string { return fmt.Sprintf("%d", n) }

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func runtimeOS() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "macos"
	default:
		return runtime.GOOS
	}
}

func osLabel(osName string) string {
	switch strings.ToLower(osName) {
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	case "macos", "darwin":
		return "macOS"
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	}
	return "未知系统"
}

// headerDecode 解析前端用 encodeURIComponent 编码过的头部。
func headerDecode(s string) string {
	if s == "" {
		return ""
	}
	if v, err := url.PathUnescape(s); err == nil {
		return v
	}
	return s
}

var winReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true,
	"LPT1": true, "LPT2": true, "LPT3": true,
}

// sanitizeRel 把前端传来的相对路径变成安全的磁盘相对路径，杜绝 ../ 穿越。
func sanitizeRel(rel string) (string, bool) {
	rel = strings.ReplaceAll(rel, "\\", "/")
	rel = strings.TrimPrefix(rel, "./")
	parts := strings.Split(rel, "/")
	clean := make([]string, 0, len(parts))
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		// 去掉盘符和非法字符
		if i == 0 && len(p) >= 2 && p[1] == ':' {
			p = p[2:]
			if p == "" {
				continue
			}
		}
		p = strings.Map(func(r rune) rune {
			switch r {
			case '<', '>', ':', '"', '|', '?', '*', 0:
				return '_'
			}
			if r < 32 {
				return -1
			}
			return r
		}, p)
		p = strings.TrimRight(p, ". ")
		if p == "" {
			continue
		}
		base := p
		if j := strings.IndexByte(base, '.'); j >= 0 {
			base = base[:j]
		}
		if winReserved[strings.ToUpper(base)] {
			p = "_" + p
		}
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		return "", false
	}
	if len(clean) > 12 { // 太深的目录结构截断，避免异常输入
		clean = clean[:12]
	}
	return filepath.Join(clean...), true
}

// uniquePath 在文件已存在时自动追加 (1)、(2) …
func uniquePath(dir, rel string) string {
	dst := filepath.Join(dir, rel)
	if _, err := os.Stat(dst); err != nil {
		return dst
	}
	ext := filepath.Ext(dst)
	stem := strings.TrimSuffix(dst, ext)
	for i := 1; i < 10000; i++ {
		cand := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Stat(cand); err != nil {
			return cand
		}
	}
	return dst
}

type helloInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	OS          string `json:"os"`
	Port        int    `json:"port"`
	Version     string `json:"version"`
	PinRequired bool   `json:"pinRequired"`
}

func fetchHello(addr string, timeout time.Duration) (*helloInfo, error) {
	client := &http.Client{Timeout: timeout}
	url := "http://" + addr + "/api/hello"
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("状态码 %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return nil, err
	}
	var info helloInfo
	if err := json.Unmarshal(b, &info); err != nil {
		return nil, err
	}
	if info.ID == "" {
		return nil, fmt.Errorf("响应格式不正确")
	}
	return &info, nil
}
