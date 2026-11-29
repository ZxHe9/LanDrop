package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const version = "2.0.0"

//go:embed web/index.html
var indexHTML []byte

//go:embed web/download.html
var downloadHTML []byte

type App struct {
	cfg      *Config
	peers    *PeerRegistry
	history  *History
	broker   *Broker
	httpPort int
	discPort int
	lanIP    string
	startAt  time.Time
}

func (a *App) logf(format string, args ...any) { log.Printf(format, args...) }

func main() {
	log.SetFlags(log.Ltime)

	var (
		portFlag = flag.Int("port", 8787, "HTTP 服务端口")
		discFlag = flag.Int("discovery-port", 8788, "UDP 广播发现端口")
		nameFlag = flag.String("name", "", "本次运行使用的设备名称（不写入配置）")
		dirFlag  = flag.String("dir", "", "本次运行使用的接收目录（不写入配置）")
		peerFlag = flag.String("peer", "", "手动添加设备，如 192.168.1.10:8787，多个用逗号分隔")
		noOpen   = flag.Bool("no-browser", false, "启动后不自动打开浏览器")
		verFlag  = flag.Bool("version", false, "显示版本号")
	)
	flag.Parse()

	if *verFlag {
		fmt.Printf("LanDrop %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return
	}

	cfg := LoadConfig()
	// 命令行参数只影响本次运行
	if *nameFlag != "" || *dirFlag != "" {
		cfg.Override(func(s *Settings) {
			if *nameFlag != "" {
				s.Name = *nameFlag
			}
			if *dirFlag != "" {
				s.DownloadDir = *dirFlag
			}
		})
	}
	if err := os.MkdirAll(cfg.Snapshot().DownloadDir, 0o755); err != nil {
		log.Printf("警告: 无法创建接收目录 %s: %v", cfg.Snapshot().DownloadDir, err)
	}

	app := &App{
		cfg:     cfg,
		peers:   NewPeerRegistry(cfg.Snapshot().ID),
		history: NewHistory(400),
		broker:  NewBroker(),
		lanIP:   localIP(),
		startAt: time.Now(),
	}

	ln, port, err := listenHTTP(*portFlag)
	if err != nil {
		log.Fatalf("无法监听端口: %v", err)
	}
	app.httpPort = port
	app.discPort = *discFlag

	// 局域网发现
	stop := make(chan struct{})
	if udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: app.discPort}); err == nil {
		_ = udp.SetReadBuffer(1 << 20)
		go app.runDiscovery(udp, stop)
	} else {
		log.Printf("警告: 广播发现不可用 (%v)，可右键「手动添加设备」按 IP 连接", err)
	}

	// 命令行手动添加的设备
	for _, addr := range strings.Split(*peerFlag, ",") {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		if !strings.Contains(addr, ":") {
			addr += ":8787"
		}
		if info, err := fetchHello(addr, 3*time.Second); err == nil {
			host, portStr, _ := net.SplitHostPort(addr)
			p := &Peer{ID: info.ID, Name: info.Name, OS: info.OS, IP: host, Version: info.Version, Manual: true}
			fmt.Sscanf(portStr, "%d", &p.Port)
			app.peers.Upsert(p)
		} else {
			log.Printf("手动添加 %s 失败: %v", addr, err)
		}
	}

	srv := &http.Server{
		Handler:           app.routes(),
		ReadHeaderTimeout: 20 * time.Second,
		IdleTimeout:       300 * time.Second,
	}

	banner(app)

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		<-sigCh
		fmt.Println("\n正在退出…")
		close(stop)
		time.Sleep(120 * time.Millisecond)
		_ = srv.Close()
	}()

	if !*noOpen {
		go func() {
			time.Sleep(400 * time.Millisecond)
			openBrowser(fmt.Sprintf("http://127.0.0.1:%d", app.httpPort))
		}()
	}

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatalf("服务异常退出: %v", err)
	}
}

func listenHTTP(preferred int) (net.Listener, int, error) {
	var lastErr error
	for p := preferred; p < preferred+20; p++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", p))
		if err == nil {
			if p != preferred {
				log.Printf("端口 %d 被占用，改用 %d", preferred, p)
			}
			return ln, p, nil
		}
		lastErr = err
	}
	return nil, 0, lastErr
}

func banner(a *App) {
	s := a.cfg.Snapshot()
	line := strings.Repeat("─", 52)
	fmt.Printf("\n  LanDrop v%s  ·  局域网互传\n  %s\n", version, line)
	fmt.Printf("  设备名称   %s\n", s.Name)
	fmt.Printf("  接收目录   %s\n", s.DownloadDir)
	if a.lanIP != "" {
		fmt.Printf("  本机访问   http://%s:%d\n", a.lanIP, a.httpPort)
	}
	fmt.Printf("  本机访问   http://127.0.0.1:%d\n", a.httpPort)
	fmt.Printf("  %s\n", line)
	fmt.Printf("  · 其他电脑用浏览器打开上面的「本机访问」地址即可互传\n")
	fmt.Printf("  · Windows 首次运行请在防火墙弹窗中勾选「专用网络」并允许\n")
	fmt.Printf("  · 关闭这个窗口 = 退出 LanDrop，请保持运行（可以最小化）\n")
	fmt.Printf("  · 按 Ctrl+C 退出\n\n")
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("无法自动打开浏览器，请手动访问 %s", url)
	}
}

// localIP 通过默认路由探测本机局域网 IP。
func localIP() string {
	if conn, err := net.Dial("udp", "8.8.8.8:80"); err == nil {
		defer conn.Close()
		if ua, ok := conn.LocalAddr().(*net.UDPAddr); ok && ua.IP != nil && !ua.IP.IsLoopback() {
			return ua.IP.String()
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipn, ok := addr.(*net.IPNet); ok {
				if ip4 := ipn.IP.To4(); ip4 != nil && !ip4.IsLoopback() && !ip4.IsLinkLocalUnicast() {
					return ip4.String()
				}
			}
		}
	}
	return "127.0.0.1"
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
