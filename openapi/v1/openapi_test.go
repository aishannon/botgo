package v1

import (
	"strings"
	"testing"

	"github.com/go-resty/resty/v2"
	"github.com/tencent-connect/botgo/version"
)

func TestComposeUserAgent_Default(t *testing.T) {
	if got := composeUserAgent(""); got != version.String() {
		t.Fatalf("got=%q, want=%q", got, version.String())
	}
	// 仅有空白也视为空，行为同上
	if got := composeUserAgent("   "); got != version.String() {
		t.Fatalf("blank should fallback to default, got=%q", got)
	}
}

func TestComposeUserAgent_WithExtra(t *testing.T) {
	got := composeUserAgent("my-app/1.0")
	want := version.String() + " my-app/1.0"
	if got != want {
		t.Fatalf("got=%q, want=%q", got, want)
	}
}

func TestComposeUserAgent_TrimsSurroundingSpaces(t *testing.T) {
	got := composeUserAgent("   my-app/1.0   ")
	want := version.String() + " my-app/1.0"
	if got != want {
		t.Fatalf("got=%q, want=%q", got, want)
	}
}

// TestWithUserAgent_UpdatesRestyHeader 直接验证 WithUserAgent
// 会同步更新 resty client 的 User-Agent header。
func TestWithUserAgent_UpdatesRestyHeader(t *testing.T) {
	o := &openAPI{restyClient: resty.New()}
	// 初始：未设置过，使用默认值
	o.restyClient.SetHeader("User-Agent", composeUserAgent(o.userAgent))
	if got := o.restyClient.Header.Get("User-Agent"); got != version.String() {
		t.Fatalf("default UA mismatch, got=%q want=%q", got, version.String())
	}

	// 设置自定义 UA
	o.WithUserAgent("my-app/2.3")
	want := version.String() + " my-app/2.3"
	if got := o.restyClient.Header.Get("User-Agent"); got != want {
		t.Fatalf("after WithUserAgent, got=%q want=%q", got, want)
	}
	// 拼接结果必然以默认 UA 起始
	if !strings.HasPrefix(o.restyClient.Header.Get("User-Agent"), version.String()) {
		t.Fatalf("UA should start with default UA prefix, got=%q", o.restyClient.Header.Get("User-Agent"))
	}

	// 传空恢复默认
	o.WithUserAgent("")
	if got := o.restyClient.Header.Get("User-Agent"); got != version.String() {
		t.Fatalf("empty WithUserAgent should restore default, got=%q", got)
	}
}
