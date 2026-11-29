package main

import (
	"encoding/json"
	"net"
	"sort"
	"sync"
	"time"
)

// Beacon 是局域网发现广播的数据包。
type Beacon struct {
	Type    string `json:"t"` // hello | bye
	ID      string `json:"id"`
	Name    string `json:"name"`
	OS      string `json:"os"`
	Port    int    `json:"port"`
	Version string `json:"ver"`
}

// Peer 是网络上一台对端设备。
type Peer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	OS       string `json:"os"`
	IP       string `json:"ip"`
	Port     int    `json:"port"`
	Version  string `json:"version"`
	Manual   bool   `json:"manual"`
	LastSeen int64  `json:"lastSeen"`
}

func (p *Peer) addr() string {
	return net.JoinHostPort(p.IP, itoa(p.Port))
}

type PeerRegistry struct {
	mu     sync.RWMutex
	peers  map[string]*Peer
	recent map[string]*Peer // 刚掉线的设备，留一段时间供界面显示
	selfID string
}

func NewPeerRegistry(selfID string) *PeerRegistry {
	return &PeerRegistry{peers: map[string]*Peer{}, recent: map[string]*Peer{}, selfID: selfID}
}

// Upsert 写入一台设备，返回「是否是新设备或地址发生了变化」。
func (r *PeerRegistry) Upsert(p *Peer) bool {
	if p == nil || p.ID == "" || p.ID == r.selfID {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.peers[p.ID]
	changed := !ok || old.IP != p.IP || old.Port != p.Port || old.Name != p.Name
	if ok {
		p.Manual = old.Manual || p.Manual
	}
	p.LastSeen = time.Now().Unix()
	delete(r.recent, p.ID)
	r.peers[p.ID] = p
	return changed
}

func (r *PeerRegistry) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, ok := r.peers[id]; ok {
		r.recent[id] = p
	}
	delete(r.peers, id)
}

// Forget 彻底删除（用于手动移除设备）。
func (r *PeerRegistry) Forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.peers, id)
	delete(r.recent, id)
}

// ListRecent 返回最近掉线的设备，最多 5 台、30 分钟内。
func (r *PeerRegistry) ListRecent() []Peer {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cutoff := time.Now().Add(-30 * time.Minute).Unix()
	out := make([]Peer, 0, len(r.recent))
	for id, p := range r.recent {
		if p.LastSeen < cutoff || p.LastSeen == 0 {
			delete(r.recent, id)
			continue
		}
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen > out[j].LastSeen })
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

func (r *PeerRegistry) Touch(id string, name, osName string, port int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, ok := r.peers[id]; ok {
		p.LastSeen = time.Now().Unix()
		if name != "" {
			p.Name = name
		}
		if osName != "" {
			p.OS = osName
		}
		if port > 0 {
			p.Port = port
		}
	}
}

func (r *PeerRegistry) Get(id string) *Peer {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if p, ok := r.peers[id]; ok {
		cp := *p
		return &cp
	}
	return nil
}

func (r *PeerRegistry) List() []Peer {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Peer, 0, len(r.peers))
	for _, p := range r.peers {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Reap 清理长时间没有心跳的设备。手动添加的设备由 HTTP 探活维护，给更长的宽限期。
func (r *PeerRegistry) Reap(ttl time.Duration) int {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for id, p := range r.peers {
		grace := ttl
		if p.Manual {
			grace = ttl * 4
		}
		if now.Sub(time.Unix(p.LastSeen, 0)) > grace {
			r.recent[id] = p
			delete(r.peers, id)
			n++
		}
	}
	return n
}

// broadcastTargets 返回所有网卡的广播地址，外加全局广播地址。
func broadcastTargets() []net.IP {
	var out []net.IP
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, ifi := range ifaces {
			if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := ifi.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipn, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				ip4 := ipn.IP.To4()
				if ip4 == nil || ipn.Mask == nil || len(ipn.Mask) != 4 {
					continue
				}
				b := make(net.IP, 4)
				for i := 0; i < 4; i++ {
					b[i] = ip4[i] | ^ipn.Mask[i]
				}
				// 跳过点对点链路 / 非广播网段
				if b.Equal(ip4) {
					continue
				}
				out = append(out, b)
			}
		}
	}
	out = append(out, net.IPv4bcast)
	return out
}

func (a *App) runDiscovery(conn *net.UDPConn, stop <-chan struct{}) {
	buf := make([]byte, 4096)

	// 接收循环
	go func() {
		for {
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			var b Beacon
			if err := json.Unmarshal(buf[:n], &b); err != nil {
				continue
			}
			if b.Type == "bye" {
				a.peers.Remove(b.ID)
				a.publishPeers()
				continue
			}
			if b.Type != "hello" || b.ID == "" || b.Port <= 0 {
				continue
			}
			p := &Peer{
				ID:      b.ID,
				Name:    firstNonEmpty(b.Name, "未命名设备"),
				OS:      b.OS,
				IP:      src.IP.String(),
				Port:    b.Port,
				Version: b.Version,
			}
			if a.peers.Upsert(p) {
				// 只对「刚发现」的设备单播回应一次，避免两端无限对射。
				a.sendBeacon(conn, net.JoinHostPort(src.IP.String(), itoa(src.Port)))
				a.logf("发现设备: %s (%s)", p.Name, p.IP)
				a.publishPeers()
			}
		}
	}()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	a.sendHello(conn)
	tick := 0
	for {
		select {
		case <-stop:
			a.sendBye(conn)
			return
		case <-ticker.C:
			tick++
			a.sendHello(conn)
			if a.peers.Reap(15*time.Second) > 0 {
				a.publishPeers()
				a.logf("有设备离线")
			}
			// 手动添加的设备每 10 秒探活一次
			if tick%5 == 0 {
				a.probeManualPeers()
			}
		}
	}
}

// publishPeers 把最新的设备列表推给所有打开的界面。
func (a *App) publishPeers() {
	a.broker.Publish("peers", map[string]any{
		"peers":  a.peers.List(),
		"recent": a.peers.ListRecent(),
	})
}

func (a *App) beacon() Beacon {
	s := a.cfg.Snapshot()
	return Beacon{Type: "hello", ID: s.ID, Name: s.Name, OS: runtimeOS(), Port: a.httpPort, Version: version}
}

func (a *App) sendHello(conn *net.UDPConn) {
	b := a.beacon()
	data, _ := json.Marshal(b)
	for _, ip := range broadcastTargets() {
		_, _ = conn.WriteToUDP(data, &net.UDPAddr{IP: ip, Port: a.discPort})
	}
}

func (a *App) sendBye(conn *net.UDPConn) {
	s := a.cfg.Snapshot()
	data, _ := json.Marshal(Beacon{Type: "bye", ID: s.ID, Name: s.Name})
	for _, ip := range broadcastTargets() {
		_, _ = conn.WriteToUDP(data, &net.UDPAddr{IP: ip, Port: a.discPort})
	}
}

func (a *App) sendBeacon(conn *net.UDPConn, addr string) {
	data, _ := json.Marshal(a.beacon())
	ua, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return
	}
	_, _ = conn.WriteToUDP(data, ua)
}

// probeManualPeers 用 HTTP 探活手动添加的设备，这样即使广播被路由器屏蔽也能保持在线。
func (a *App) probeManualPeers() {
	for _, p := range a.peers.List() {
		if !p.Manual {
			continue
		}
		go func(p Peer) {
			info, err := fetchHello(p.addr(), 2*time.Second)
			if err != nil {
				return
			}
			a.peers.Upsert(&Peer{
				ID: info.ID, Name: info.Name, OS: info.OS,
				IP: p.IP, Port: p.Port, Version: info.Version, Manual: true,
			})
		}(p)
	}
}
