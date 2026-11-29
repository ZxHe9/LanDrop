package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Settings 是可以持久化到磁盘的全部配置项。
type Settings struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DownloadDir string `json:"downloadDir"`
	Pin         string `json:"pin"`
}

// Config 在 Settings 外面加了一把读写锁，方便多处并发读取。
type Config struct {
	mu sync.RWMutex
	s  Settings
}

func newID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "ld-000000000000"
	}
	return "ld-" + hex.EncodeToString(b)
}

func configDir() string {
	if d := os.Getenv("LANDROP_HOME"); d != "" {
		return d
	}
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return filepath.Join(d, "landrop")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".landrop")
}

func configFile() string { return filepath.Join(configDir(), "config.json") }

func defaultDeviceName() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "我的设备"
	}
	if i := strings.IndexByte(h, '.'); i > 0 {
		h = h[:i]
	}
	return h
}

// xdgDownloadDir 读取 Linux 桌面环境的“下载”目录（中文系统通常是 ~/下载）。
func xdgDownloadDir() string {
	home := os.Getenv("HOME")
	if home == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(home, ".config", "user-dirs.dirs"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "XDG_DOWNLOAD_DIR=") {
			continue
		}
		v := strings.TrimPrefix(line, "XDG_DOWNLOAD_DIR=")
		v = strings.Trim(v, `"'`)
		v = strings.ReplaceAll(v, "$HOME", home)
		if v != "" && filepath.IsAbs(v) {
			return v
		}
	}
	return ""
}

func defaultDownloadDir() string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		if p := os.Getenv("USERPROFILE"); p != "" {
			return filepath.Join(p, "Downloads", "LanDrop")
		}
		return filepath.Join(home, "Downloads", "LanDrop")
	}
	if d := xdgDownloadDir(); d != "" {
		return filepath.Join(d, "LanDrop")
	}
	if h := os.Getenv("HOME"); h != "" {
		if st, err := os.Stat(filepath.Join(h, "Downloads")); err == nil && st.IsDir() {
			return filepath.Join(h, "Downloads", "LanDrop")
		}
	}
	return filepath.Join(home, "LanDrop")
}

func LoadConfig() *Config {
	c := &Config{}
	if b, err := os.ReadFile(configFile()); err == nil {
		_ = json.Unmarshal(b, &c.s)
	}
	changed := false
	if c.s.ID == "" {
		c.s.ID = newID()
		changed = true
	}
	if c.s.Name == "" {
		c.s.Name = defaultDeviceName()
		changed = true
	}
	if c.s.DownloadDir == "" {
		c.s.DownloadDir = defaultDownloadDir()
		changed = true
	}
	if changed {
		_ = c.Save()
	}
	return c
}

func (c *Config) Snapshot() Settings {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.s
}

// Override 只在内存中改写配置，用于命令行参数覆盖。
func (c *Config) Override(fn func(*Settings)) {
	c.mu.Lock()
	fn(&c.s)
	c.mu.Unlock()
}

// Update 在写锁内修改配置并立即落盘。
func (c *Config) Update(fn func(*Settings)) error {
	c.mu.Lock()
	fn(&c.s)
	c.mu.Unlock()
	return c.Save()
}

func (c *Config) Save() error {
	s := c.Snapshot()
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	tmp := configFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, configFile())
}
