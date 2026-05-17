package dedup

import (
	"sort"
	"sync"
	"time"
)

// 默认参数：覆盖典型的消息回调去重场景，避免长时间运行后内存无限膨胀。
const (
	defaultMemoryTTL      = 5 * time.Minute // ttl 传 0 时使用的默认值
	defaultMemoryCapacity = 100000          // 默认最大条目数；超出后触发清理
	defaultCleanInterval  = 1 * time.Minute // 后台清理周期
)

// MemoryOption 用于自定义 MemoryDeduplicator 的参数。
type MemoryOption func(*MemoryDeduplicator)

// WithCapacity 设置最大条目数，<=0 表示不限制。
// 当 map 中条目数超过 capacity 时，会触发一次同步清理（先清过期，再按时间顺序裁剪）。
func WithCapacity(capacity int) MemoryOption {
	return func(m *MemoryDeduplicator) {
		m.capacity = capacity
	}
}

// MemoryDeduplicator 基于内存 map 的查重器实现。
//
// 内置 TTL 与最大容量限制，并启动后台 goroutine 定期清理过期数据。
// 适合单进程场景；分布式部署请实现 Deduplicator 接口接入 Redis 等外部存储。
type MemoryDeduplicator struct {
	mu       sync.Mutex
	entries  map[string]time.Time // key = appID + "|" + id, value = 写入时间
	ttl      time.Duration
	capacity int
}

// NewMemoryDeduplicator 创建一个内存查重器。
// ttl 为条目存活时间，必须显式传入；当 ttl <= 0 时使用默认值（5 分钟）。
func NewMemoryDeduplicator(ttl time.Duration, opts ...MemoryOption) *MemoryDeduplicator {
	if ttl <= 0 {
		ttl = defaultMemoryTTL
	}
	m := &MemoryDeduplicator{
		entries:  make(map[string]time.Time),
		ttl:      ttl,
		capacity: defaultMemoryCapacity,
	}
	for _, opt := range opts {
		opt(m)
	}

	// 启动后台清理 goroutine
	go m.cleanLoop()
	return m
}

// IsDuplicate 实现 Deduplicator 接口。
func (m *MemoryDeduplicator) IsDuplicate(appID, id string) (bool, error) {
	if id == "" {
		// 没有 id 不参与查重
		return false, nil
	}
	key := appID + "|" + id
	now := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()

	if ts, ok := m.entries[key]; ok {
		// 命中且未过期，视为重复
		if m.ttl <= 0 || now.Sub(ts) < m.ttl {
			return true, nil
		}
		// 过期则视为新消息，刷新写入时间
	}

	m.entries[key] = now

	// 超出容量则同步触发一次清理
	if m.capacity > 0 && len(m.entries) > m.capacity {
		m.evictLocked(now)
	}
	return false, nil
}

// cleanLoop 周期性清理过期条目。
func (m *MemoryDeduplicator) cleanLoop() {
	ticker := time.NewTicker(defaultCleanInterval)
	defer ticker.Stop()
	for range ticker.C {
		m.mu.Lock()
		m.cleanExpiredLocked(time.Now())
		m.mu.Unlock()
	}
}

// cleanExpiredLocked 清理过期条目，调用前需持有 m.mu。
func (m *MemoryDeduplicator) cleanExpiredLocked(now time.Time) {
	if m.ttl <= 0 {
		return
	}
	for k, ts := range m.entries {
		if now.Sub(ts) >= m.ttl {
			delete(m.entries, k)
		}
	}
}

// evictLocked 在容量超限时执行清理，调用前需持有 m.mu。
// 策略：先清理过期条目；如仍超限，则按写入时间最早的部分进行裁剪，保留最近 capacity 条。
func (m *MemoryDeduplicator) evictLocked(now time.Time) {
	m.cleanExpiredLocked(now)
	if m.capacity <= 0 || len(m.entries) <= m.capacity {
		return
	}

	type kv struct {
		key string
		ts  time.Time
	}
	all := make([]kv, 0, len(m.entries))
	for k, t := range m.entries {
		all = append(all, kv{k, t})
	}
	// 按写入时间升序排序（最早的在前），裁剪最早的 toRemove 条。
	sort.Slice(all, func(i, j int) bool {
		return all[i].ts.Before(all[j].ts)
	})
	toRemove := len(all) - m.capacity
	for i := 0; i < toRemove; i++ {
		delete(m.entries, all[i].key)
	}
}
