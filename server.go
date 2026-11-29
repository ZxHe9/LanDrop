package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.handleIndex)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })

	mux.HandleFunc("GET /api/info", a.handleInfo)
	mux.HandleFunc("GET /api/hello", a.handleHello)
	mux.HandleFunc("GET /api/peers", a.handlePeers)
	mux.HandleFunc("POST /api/peers/manual", a.handleManualPeer)
	mux.HandleFunc("DELETE /api/peers/{id}", a.handleForgetPeer)
	mux.HandleFunc("GET /api/history", a.handleHistory)
	mux.HandleFunc("POST /api/history/clear", a.handleHistoryClear)
	mux.HandleFunc("GET /api/config", a.handleConfigGet)
	mux.HandleFunc("POST /api/config", a.handleConfigSet)
	mux.HandleFunc("POST /api/upload", a.handleUpload)
	mux.HandleFunc("POST /api/text", a.handleText)
	mux.HandleFunc("POST /api/sent", a.handleSent)
	mux.HandleFunc("GET /api/events", a.handleEvents)
	mux.HandleFunc("GET /api/file/{id}", a.handleFile)
	mux.HandleFunc("POST /api/open-folder", a.handleOpenFolder)
	mux.HandleFunc("GET /download", a.handleDownloadPage)
	mux.HandleFunc("GET /download/windows", a.handleClientDownload)

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Content-Type, X-LanDrop-Pin, X-LanDrop-From, X-LanDrop-Rel, X-LanDrop-Name, X-LanDrop-Id")
		h.Set("Access-Control-Expose-Headers", "X-LanDrop-NeedPin")
		h.Set("Access-Control-Allow-Private-Network", "true")
		h.Set("Access-Control-Max-Age", "86400")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------- 基础信息

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, must-revalidate")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errBody(msg string) map[string]any {
	return map[string]any{"ok": false, "error": msg}
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(indexHTML)
}

type infoResponse struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	OS               string `json:"os"`
	OSLabel          string `json:"osLabel"`
	IP               string `json:"ip"`
	Port             int    `json:"port"`
	Version          string `json:"version"`
	DownloadDir      string `json:"downloadDir"`
	PinRequired      bool   `json:"pinRequired"`
	Peers            []Peer `json:"peers"`
	Recent           []Peer `json:"recent"`
	HasWindowsClient bool   `json:"hasWindowsClient"`
}

func (a *App) handleInfo(w http.ResponseWriter, r *http.Request) {
	s := a.cfg.Snapshot()
	writeJSON(w, 200, infoResponse{
		ID:               s.ID,
		Name:             s.Name,
		OS:               runtimeOS(),
		OSLabel:          osLabel(runtimeOS()),
		IP:               a.lanIP,
		Port:             a.httpPort,
		Version:          version,
		DownloadDir:      s.DownloadDir,
		PinRequired:      s.Pin != "",
		Peers:            a.peers.List(),
		Recent:           a.peers.ListRecent(),
		HasWindowsClient: len(windowsClient) > 0,
	})
}

func (a *App) handleHello(w http.ResponseWriter, r *http.Request) {
	s := a.cfg.Snapshot()
	writeJSON(w, 200, helloInfo{
		ID: s.ID, Name: s.Name, OS: runtimeOS(),
		Port: a.httpPort, Version: version, PinRequired: s.Pin != "",
	})
}

func (a *App) handlePeers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "peers": a.peers.List(), "recent": a.peers.ListRecent()})
}

// ---------------------------------------------------------------- 设备管理

func (a *App) handleManualPeer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Addr string `json:"addr"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, 400, errBody("请求格式不正确"))
		return
	}
	addr := strings.TrimSpace(req.Addr)
	addr = strings.TrimPrefix(addr, "http://")
	addr = strings.TrimSuffix(addr, "/")
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		// 只给了 IP，补默认端口
		host = addr
		portStr = "8787"
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 || host == "" {
		writeJSON(w, 400, errBody("地址格式应为 192.168.1.10 或 192.168.1.10:8787"))
		return
	}
	full := net.JoinHostPort(host, portStr)
	info, err := fetchHello(full, 4*time.Second)
	if err != nil {
		writeJSON(w, 502, errBody("连接失败："+err.Error()))
		return
	}
	if info.ID == a.cfg.Snapshot().ID {
		writeJSON(w, 400, errBody("这就是本机地址"))
		return
	}
	p := &Peer{
		ID: info.ID, Name: firstNonEmpty(info.Name, "未命名设备"), OS: info.OS,
		IP: host, Port: port, Version: info.Version, Manual: true,
	}
	a.peers.Upsert(p)
	writeJSON(w, 200, map[string]any{"ok": true, "peer": p})
}

func (a *App) handleForgetPeer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.peers.Forget(id)
	a.publishPeers()
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---------------------------------------------------------------- 记录

func (a *App) handleHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "items": a.history.List()})
}

func (a *App) handleHistoryClear(w http.ResponseWriter, r *http.Request) {
	a.history.Clear()
	a.broker.Publish("history-clear", map[string]any{})
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---------------------------------------------------------------- 配置

func (a *App) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	s := a.cfg.Snapshot()
	writeJSON(w, 200, map[string]any{
		"ok": true, "id": s.ID, "name": s.Name,
		"downloadDir": s.DownloadDir, "pin": s.Pin,
	})
}

func (a *App) handleConfigSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        *string `json:"name"`
		DownloadDir *string `json:"downloadDir"`
		Pin         *string `json:"pin"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, errBody("请求格式不正确"))
		return
	}
	var dirErr string
	err := a.cfg.Update(func(s *Settings) {
		if req.Name != nil {
			if n := strings.TrimSpace(*req.Name); n != "" && len(n) <= 64 {
				s.Name = n
			}
		}
		if req.Pin != nil {
			s.Pin = strings.TrimSpace(*req.Pin)
		}
		if req.DownloadDir != nil {
			d := strings.TrimSpace(*req.DownloadDir)
			if d == "" {
				d = defaultDownloadDir()
			}
			if strings.HasPrefix(d, "~/") {
				if home, err := os.UserHomeDir(); err == nil {
					d = filepath.Join(home, d[2:])
				}
			}
			abs, err := filepath.Abs(d)
			if err != nil {
				dirErr = "目录路径不正确"
				return
			}
			if err := os.MkdirAll(abs, 0o755); err != nil {
				dirErr = "无法创建目录：" + err.Error()
				return
			}
			s.DownloadDir = abs
		}
	})
	if dirErr != "" {
		writeJSON(w, 400, errBody(dirErr))
		return
	}
	if err != nil {
		writeJSON(w, 500, errBody("保存失败："+err.Error()))
		return
	}
	s := a.cfg.Snapshot()
	a.logf("设置已更新: 设备名=%s 接收目录=%s", s.Name, s.DownloadDir)
	writeJSON(w, 200, map[string]any{"ok": true, "name": s.Name, "downloadDir": s.DownloadDir, "pin": s.Pin})
}

// ---------------------------------------------------------------- 接收文件

func (a *App) pinOK(r *http.Request) bool {
	pin := a.cfg.Snapshot().Pin
	if pin == "" {
		return true
	}
	got := r.Header.Get("X-LanDrop-Pin")
	return subtle.ConstantTimeCompare([]byte(got), []byte(pin)) == 1
}

func (a *App) rejectPin(w http.ResponseWriter) {
	w.Header().Set("X-LanDrop-NeedPin", "1")
	writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "需要配对码", "needPin": true})
}

func (a *App) handleUpload(w http.ResponseWriter, r *http.Request) {
	if !a.pinOK(r) {
		a.rejectPin(w)
		return
	}
	snap := a.cfg.Snapshot()
	from := firstNonEmpty(headerDecode(r.Header.Get("X-LanDrop-From")), "未知设备")
	rel := firstNonEmpty(headerDecode(r.Header.Get("X-LanDrop-Rel")), headerDecode(r.Header.Get("X-LanDrop-Name")))
	safe, ok := sanitizeRel(rel)
	if !ok {
		writeJSON(w, 400, errBody("文件名不合法"))
		return
	}
	if err := os.MkdirAll(snap.DownloadDir, 0o755); err != nil {
		writeJSON(w, 500, errBody("无法创建接收目录："+err.Error()))
		return
	}
	dst := uniquePath(snap.DownloadDir, safe)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		writeJSON(w, 500, errBody("无法创建子目录"))
		return
	}

	itemID := shortID()
	total := r.ContentLength
	a.broker.Publish("recv-start", map[string]any{
		"id": itemID, "name": safe, "size": total, "from": from,
	})

	tmp := dst + ".ldpart"
	f, err := os.Create(tmp)
	if err != nil {
		writeJSON(w, 500, errBody("无法写入文件："+err.Error()))
		return
	}
	buf := make([]byte, 256<<10)
	var written int64
	lastPush := time.Now()
	for {
		n, rerr := r.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				_ = os.Remove(tmp)
				writeJSON(w, 500, errBody("写入失败："+werr.Error()))
				return
			}
			written += int64(n)
			if time.Since(lastPush) > 400*time.Millisecond {
				lastPush = time.Now()
				a.broker.Publish("recv-progress", map[string]any{"id": itemID, "written": written, "size": total})
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			_ = os.Remove(tmp)
			writeJSON(w, 500, errBody("接收中断："+rerr.Error()))
			return
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		writeJSON(w, 500, errBody("关闭文件失败"))
		return
	}
	if total > 0 && written != total {
		_ = os.Remove(tmp)
		writeJSON(w, 500, errBody("数据不完整"))
		return
	}
	if err := os.Rename(tmp, dst); err != nil {
		// Windows 上跨盘或占用时重试一次
		if err2 := copyFile(tmp, dst); err2 == nil {
			_ = os.Remove(tmp)
		} else {
			_ = os.Remove(tmp)
			writeJSON(w, 500, errBody("保存失败："+err.Error()))
			return
		}
	}

	item := a.history.Add(Item{
		ID: itemID, Kind: "file", Dir: "in", Name: safe, Size: written,
		From: from, Path: dst, Folder: filepath.Dir(dst),
	})
	a.logf("收到文件: %s (%s) 来自 %s", safe, humanSize(written), from)
	a.broker.Publish("recv-done", map[string]any{"item": item, "saved": dst})
	writeJSON(w, 200, map[string]any{"ok": true, "id": itemID, "saved": dst, "size": written})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// handleText 接收一段文本（剪贴板分享）。
func (a *App) handleText(w http.ResponseWriter, r *http.Request) {
	if !a.pinOK(r) {
		a.rejectPin(w)
		return
	}
	var req struct {
		From string `json:"from"`
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, 400, errBody("请求格式不正确"))
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" {
		writeJSON(w, 400, errBody("内容为空"))
		return
	}
	item := a.history.Add(Item{
		Kind: "text", Dir: "in", Text: req.Text,
		From: firstNonEmpty(req.From, "未知设备"), Name: "文本片段",
	})
	a.logf("收到文本 (%d 字) 来自 %s", len([]rune(req.Text)), item.From)
	a.broker.Publish("text-in", map[string]any{"item": item})
	writeJSON(w, 200, map[string]any{"ok": true, "id": item.ID})
}

// handleSent 记录一条「本机发出」的记录，仅用于界面展示。
func (a *App) handleSent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, 400, errBody("请求格式不正确"))
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeJSON(w, 400, errBody("文件名为空"))
		return
	}
	item := a.history.Add(Item{Kind: "file", Dir: "out", Name: req.Name, Size: req.Size, To: req.To})
	writeJSON(w, 200, map[string]any{"ok": true, "item": item})
}

// ---------------------------------------------------------------- 事件流

func (a *App) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "不支持 SSE", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	_, _ = io.WriteString(w, ": connected\n\n")
	fl.Flush()

	ch := a.broker.Subscribe()
	defer a.broker.Unsubscribe(ch)
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			if _, err := w.Write(msg); err != nil {
				return
			}
			fl.Flush()
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

// ---------------------------------------------------------------- 杂项

func (a *App) handleFile(w http.ResponseWriter, r *http.Request) {
	item, ok := a.history.Get(r.PathValue("id"))
	if !ok || item.Kind != "file" || item.Path == "" {
		http.Error(w, "文件不存在", 404)
		return
	}
	if _, err := os.Stat(item.Path); err != nil {
		http.Error(w, "文件已被移动或删除", 404)
		return
	}
	if r.URL.Query().Get("dl") != "" {
		w.Header().Set("Content-Disposition", disposition(item.Name))
	}
	http.ServeFile(w, r, item.Path)
}

func disposition(name string) string {
	if d := mime.FormatMediaType("attachment", map[string]string{"filename": name}); d != "" {
		return d
	}
	return "attachment"
}

func (a *App) handleOpenFolder(w http.ResponseWriter, r *http.Request) {
	dir := a.cfg.Snapshot().DownloadDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeJSON(w, 500, errBody(err.Error()))
		return
	}
	var err error
	switch runtime.GOOS {
	case "windows":
		err = exec.Command("explorer", dir).Start()
	case "darwin":
		err = exec.Command("open", dir).Start()
	default:
		err = exec.Command("xdg-open", dir).Start()
	}
	if err != nil {
		writeJSON(w, 500, errBody("无法打开文件夹："+err.Error()))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "dir": dir})
}

func (a *App) handleDownloadPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(downloadHTML)
}

func (a *App) handleClientDownload(w http.ResponseWriter, r *http.Request) {
	if len(windowsClient) == 0 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `<meta charset="utf-8"><body style="font-family:system-ui;padding:40px">`+
			`<h3>这个构建里没有内置 Windows 客户端</h3>`+
			`<p>请使用源码重新打包：<code>make windows</code>。</p>`)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", disposition("LanDrop.exe"))
	w.Header().Set("Content-Length", strconv.Itoa(len(windowsClient)))
	_, _ = w.Write(windowsClient)
}

// ---------------------------------------------------------------- 小工具

var errNotFound = errors.New("not found")
