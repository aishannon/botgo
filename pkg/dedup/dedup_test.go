package dedup

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestMemoryDeduplicator_Basic(t *testing.T) {
	d := NewMemoryDeduplicator(time.Second, WithCapacity(100))

	dup, err := d.IsDuplicate("app1", "msg1")
	if err != nil || dup {
		t.Fatalf("expect first call not duplicate, got dup=%v err=%v", dup, err)
	}

	dup, err = d.IsDuplicate("app1", "msg1")
	if err != nil || !dup {
		t.Fatalf("expect second call duplicate, got dup=%v err=%v", dup, err)
	}

	// 不同 appID 视为不同消息
	dup, err = d.IsDuplicate("app2", "msg1")
	if err != nil || dup {
		t.Fatalf("expect different appID not duplicate, got dup=%v err=%v", dup, err)
	}

	// 空 id 不参与查重
	dup, err = d.IsDuplicate("app1", "")
	if err != nil || dup {
		t.Fatalf("expect empty id not duplicate, got dup=%v err=%v", dup, err)
	}
}

func TestMemoryDeduplicator_TTL(t *testing.T) {
	d := NewMemoryDeduplicator(50 * time.Millisecond)

	if dup, _ := d.IsDuplicate("app", "id"); dup {
		t.Fatal("first call should not be duplicate")
	}
	time.Sleep(80 * time.Millisecond)
	if dup, _ := d.IsDuplicate("app", "id"); dup {
		t.Fatal("after TTL expired, should not be duplicate")
	}
}

func TestMemoryDeduplicator_DefaultTTL(t *testing.T) {
	// ttl <= 0 时应使用默认值（5 分钟）
	d := NewMemoryDeduplicator(0)
	if d.ttl != defaultMemoryTTL {
		t.Fatalf("expect default ttl=%v, got %v", defaultMemoryTTL, d.ttl)
	}
	d2 := NewMemoryDeduplicator(-time.Second)
	if d2.ttl != defaultMemoryTTL {
		t.Fatalf("expect default ttl when negative, got %v", d2.ttl)
	}
}

func TestMemoryDeduplicator_Capacity(t *testing.T) {
	d := NewMemoryDeduplicator(time.Hour, WithCapacity(3))
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		if dup, _ := d.IsDuplicate("app", id); dup {
			t.Fatalf("idx=%d id=%s unexpected duplicate", i, id)
		}
	}
	// 容量限制为 3，最旧的 a/b 应已被淘汰
	if len(d.entries) > 3 {
		t.Fatalf("entries should be trimmed to capacity, got %d", len(d.entries))
	}
}

func TestMemoryDeduplicator_Concurrent(t *testing.T) {
	d := NewMemoryDeduplicator(time.Minute, WithCapacity(10000))
	var wg sync.WaitGroup
	const N = 100
	hits := make([]bool, N)
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			dup, _ := d.IsDuplicate("app", "same-id")
			hits[i] = dup
		}(i)
	}
	wg.Wait()

	dupCount := 0
	for _, v := range hits {
		if v {
			dupCount++
		}
	}
	// 第一次写入不算重复，其余 N-1 次应都被识别为重复
	if dupCount != N-1 {
		t.Fatalf("expect %d duplicates, got %d", N-1, dupCount)
	}
}

// stubDedup 用于验证 Register 注册自定义实现是否生效。
type stubDedup struct {
	called bool
	err    error
}

func (s *stubDedup) IsDuplicate(appID, id string) (bool, error) {
	s.called = true
	return true, s.err
}

func TestRegister_CustomImpl(t *testing.T) {
	// 保存并恢复默认实现，避免影响其它测试
	origin := Default()
	defer Register(origin)

	myErr := errors.New("custom-err")
	stub := &stubDedup{err: myErr}
	Register(stub)

	dup, err := IsDuplicate("app", "x")
	if !dup || err != myErr {
		t.Fatalf("expect dup=true err=%v, got dup=%v err=%v", myErr, dup, err)
	}
	if !stub.called {
		t.Fatal("custom dedup not called")
	}

	// Register(nil) 应清空已注册实现，后续 IsDuplicate 不再查重
	Register(nil)
	if Default() != nil {
		t.Fatal("Register(nil) should clear default")
	}
	dup, err = IsDuplicate("app", "x")
	if dup || err != nil {
		t.Fatalf("expect no-op when no impl registered, got dup=%v err=%v", dup, err)
	}
}

func TestIsDuplicate_NoImpl(t *testing.T) {
	// 保存并恢复默认实现，避免影响其它测试
	origin := Default()
	defer Register(origin)

	Register(nil)
	if Default() != nil {
		t.Fatal("default should be nil after clear")
	}
	dup, err := IsDuplicate("app", "id")
	if dup || err != nil {
		t.Fatalf("expect (false, nil) when no impl registered, got dup=%v err=%v", dup, err)
	}
}
