// Package dedup 提供消息查重能力。
//
// 该包定义了统一的 Deduplicator 接口，业务方可以通过 Register 注册自定义实现
// （例如基于内存、Redis、本地文件等），以适配单机或分布式/持久化场景。
//
// 默认情况下没有注册任何查重实现，IsDuplicate 始终返回 (false, nil)，即不进行查重。
// 业务方需要查重能力时，应显式调用 Register 注册一个实现。
//
// 典型使用方式：
//
//	// 1. 使用内置的内存实现（ttl 必须显式传入，0 时使用默认值 5 分钟）
//	dedup.Register(dedup.NewMemoryDeduplicator(5 * time.Minute))
//	dup, err := dedup.IsDuplicate("appid_xxx", "msg_id_xxx")
//
//	// 2. 注册自定义实现（例如基于 Redis）
//	dedup.Register(myRedisDeduplicator)
//	dup, err := dedup.IsDuplicate("appid_xxx", "msg_id_xxx")
package dedup

import "sync"

// Deduplicator 消息查重接口。
//
// IsDuplicate 用于判断指定 appID + id 的消息是否已经处理过。
//   - 若该消息此前未出现过，实现需要将其记录下来，并返回 (false, nil)；
//   - 若该消息此前已出现过，实现应返回 (true, nil)；
//   - 若查询/写入存储过程中出现错误，应返回 (false, err)，由调用方决定如何处理。
//
// 实现需要保证并发安全。
type Deduplicator interface {
	IsDuplicate(appID, id string) (bool, error)
}

// 当前注册的查重实现。默认为 nil，表示不进行查重。
var (
	mu           sync.RWMutex
	defaultDedup Deduplicator
)

// Register 注册查重实现。
// 传入 nil 表示清空当前注册的实现，后续 IsDuplicate 将不再进行查重。
func Register(d Deduplicator) {
	mu.Lock()
	defaultDedup = d
	mu.Unlock()
}

// Default 返回当前注册的查重实现。未注册时返回 nil。
func Default() Deduplicator {
	mu.RLock()
	defer mu.RUnlock()
	return defaultDedup
}

// IsDuplicate 使用当前注册的查重实现判断消息是否重复。
// 若未注册任何实现，则不进行查重，直接返回 (false, nil)。
func IsDuplicate(appID, id string) (bool, error) {
	d := Default()
	if d == nil {
		return false, nil
	}
	return d.IsDuplicate(appID, id)
}
