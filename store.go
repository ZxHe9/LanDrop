package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Item 是一条传输记录（收到的文件、发出的文件、或者一段文本）。
type Item struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // file | text
	Dir    string `json:"dir"`  // in | out
	Name   string `json:"name,omitempty"`
	Size   int64  `json:"size,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Text   string `json:"text,omitempty"`
	At     int64  `json:"at"`
	Path   string `json:"-"`
	Folder string `json:"-"`
}

type History struct {
	mu    sync.RWMutex
	items []Item
	max   int
}

func NewHistory(max int) *History { return &History{max: max} }

func (h *History) Add(it Item) Item {
	h.mu.Lock()
	defer h.mu.Unlock()
	if it.ID == "" {
		it.ID = shortID()
	}
	if it.At == 0 {
		it.At = time.Now().UnixMilli()
	}
	h.items = append([]Item{it}, h.items...)
	if len(h.items) > h.max {
		h.items = h.items[:h.max]
	}
	return it
}

func (h *History) List() []Item {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]Item, len(h.items))
	copy(out, h.items)
	return out
}

func (h *History) Get(id string) (Item, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, it := range h.items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

func (h *History) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.items = nil
}

func shortID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Broker 是一个极简的 SSE 广播器。
type Broker struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

func NewBroker() *Broker { return &Broker{subs: map[chan []byte]struct{}{}} }

func (b *Broker) Subscribe() chan []byte {
	ch := make(chan []byte, 64)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *Broker) Unsubscribe(ch chan []byte) {
	b.mu.Lock()
	delete(b.subs, ch)
	b.mu.Unlock()
	close(ch)
}

func (b *Broker) Publish(event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, data))
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- msg:
		default:
			// 客户端太慢，丢弃这一条，不能阻塞整个服务
		}
	}
}
