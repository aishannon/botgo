package message

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

// 题目给出的样例字符串：6 个表情，中间夹一个 😔 字符
//
//	<faceType=1,faceId="14",ext="eyJ0ZXh0Ijoi5b6u56yRIn0=">😔
//	<faceType=1,faceId="1", ext="eyJ0ZXh0Ijoi5pKH5Zi0In0=">
//	<faceType=1,faceId="49",ext="eyJ0ZXh0Ijoi5oul5oqxIn0=">
//	<faceType=1,faceId="3", ext="eyJ0ZXh0Ijoi5Y+R5ZGGIn0=">
//	<faceType=1,faceId="7", ext="eyJ0ZXh0Ijoi6Zet5Zi0In0=">
//	<faceType=1,faceId="2", ext="eyJ0ZXh0Ijoi6ImyIn0=">
//
// 各 ext base64 解出的 text 依次为：微笑 / 撇嘴 / 拥抱 / 发呆 / 闭嘴 / 色
const sampleSequence = `<faceType=1,faceId="14",ext="eyJ0ZXh0Ijoi5b6u56yRIn0=">😔` +
	`<faceType=1,faceId="1",ext="eyJ0ZXh0Ijoi5pKH5Zi0In0=">` +
	`<faceType=1,faceId="49",ext="eyJ0ZXh0Ijoi5oul5oqxIn0=">` +
	`<faceType=1,faceId="3",ext="eyJ0ZXh0Ijoi5Y+R5ZGGIn0=">` +
	`<faceType=1,faceId="7",ext="eyJ0ZXh0Ijoi6Zet5Zi0In0=">` +
	`<faceType=1,faceId="2",ext="eyJ0ZXh0Ijoi6ImyIn0=">`

// makeNode 构造单个表情节点字符串，便于测试不同属性顺序。
func makeNode(faceType StickerType, faceID string, text string) string {
	ext := base64.StdEncoding.EncodeToString([]byte(`{"text":"` + text + `"}`))
	return fmt.Sprintf(`<faceType=%d,faceId="%s",ext="%s">`, int(faceType), faceID, ext)
}

func TestStickerType_Prefix(t *testing.T) {
	cases := []struct {
		typ    StickerType
		prefix string
	}{
		{StickerTypeFace, "表情"},
		{StickerTypeEmoji, "emoji"},
		{StickerTypeAnimated, "超级表情"},
		{StickerTypePurchased, "商城表情"},
		{StickerTypeSmall, "小表情"},
		{StickerTypeImage, "图片表情"},
		{StickerType(99), "表情"}, // 未知类型回退
		{StickerType(0), "表情"},  // 零值回退
	}
	for _, c := range cases {
		if got := c.typ.Prefix(); got != c.prefix {
			t.Errorf("StickerType(%d).Prefix()=%q, want %q", int(c.typ), got, c.prefix)
		}
	}
}

func TestStickerType_Valid(t *testing.T) {
	for _, typ := range []StickerType{
		StickerTypeFace, StickerTypeEmoji, StickerTypeAnimated,
		StickerTypePurchased, StickerTypeSmall, StickerTypeImage,
	} {
		if !typ.Valid() {
			t.Errorf("%d should be valid", int(typ))
		}
	}
	for _, typ := range []StickerType{0, 7, 99, -1} {
		if StickerType(typ).Valid() {
			t.Errorf("%d should be invalid", int(typ))
		}
	}
}

func TestParseEmojiText_Sample(t *testing.T) {
	got := ParseEmojiText(sampleSequence)
	want := "[表情 微笑]😔[表情 撇嘴][表情 拥抱][表情 发呆][表情 闭嘴][表情 色]"
	if got != want {
		t.Fatalf("got=%q\nwant=%q", got, want)
	}
}

func TestParseEmojis_Sample(t *testing.T) {
	es := ParseEmojis(sampleSequence)
	if len(es) != 6 {
		t.Fatalf("len=%d, want 6", len(es))
	}

	wantTexts := []string{"微笑", "撇嘴", "拥抱", "发呆", "闭嘴", "色"}
	wantIDs := []string{"14", "1", "49", "3", "7", "2"}
	for i, e := range es {
		if e.FaceType != StickerTypeFace {
			t.Errorf("[%d] faceType=%d, want %d", i, e.FaceType, StickerTypeFace)
		}
		if e.FaceID != wantIDs[i] {
			t.Errorf("[%d] faceID=%q, want %q", i, e.FaceID, wantIDs[i])
		}
		if e.Text() != wantTexts[i] {
			t.Errorf("[%d] text=%q, want %q", i, e.Text(), wantTexts[i])
		}
	}
}

// TestParseEmojiText_AllStickerTypes 验证 6 种类型各自渲染前缀正确。
func TestParseEmojiText_AllStickerTypes(t *testing.T) {
	in := makeNode(StickerTypeFace, "1", "微笑") +
		makeNode(StickerTypeEmoji, "2", "😊") +
		makeNode(StickerTypeAnimated, "3", "派对") +
		makeNode(StickerTypePurchased, "4", "皮卡丘") +
		makeNode(StickerTypeSmall, "5", "OK") +
		makeNode(StickerTypeImage, "6", "doge.gif")
	got := ParseEmojiText(in)
	want := "[表情 微笑]" +
		"[emoji 😊]" +
		"[超级表情 派对]" +
		"[商城表情 皮卡丘]" +
		"[小表情 OK]" +
		"[图片表情 doge.gif]"
	if got != want {
		t.Fatalf("got=%q\nwant=%q", got, want)
	}
}

// TestParseEmojiText_UnknownStickerType 未知 faceType 应回退到 "表情" 前缀。
func TestParseEmojiText_UnknownStickerType(t *testing.T) {
	in := makeNode(StickerType(99), "1", "未知")
	got := ParseEmojiText(in)
	want := "[表情 未知]"
	if got != want {
		t.Fatalf("got=%q want=%q", got, want)
	}
}

func TestParseEmojiText_AttrOrderInsensitive(t *testing.T) {
	// 与 makeNode 默认顺序不同：ext 在前、faceType 在后。
	ext := base64.StdEncoding.EncodeToString([]byte(`{"text":"惊讶"}`))
	in := `pre <ext="` + ext + `",faceId="9",faceType=2> post`
	got := ParseEmojiText(in)
	// faceType=2 -> StickerTypeEmoji -> 前缀 "emoji"
	want := "pre [emoji 惊讶] post"
	if got != want {
		t.Fatalf("got=%q want=%q", got, want)
	}
}

func TestParseEmojiText_JSONEscaped(t *testing.T) {
	in := `\u003cfaceType=1,faceId=\"14\",ext=\"eyJ0ZXh0Ijoi5b6u56yRIn0=\"\u003e`
	got := ParseEmojiText(in)
	if got != "[表情 微笑]" {
		t.Fatalf("got=%q", got)
	}
}

func TestParseEmojiText_NoEmoji(t *testing.T) {
	in := "just plain text 😔"
	if got := ParseEmojiText(in); got != in {
		t.Fatalf("got=%q want=%q", got, in)
	}
}

func TestParseEmojiText_FallbackOnBadExt(t *testing.T) {
	// ext 不是合法 base64+json，整个标签会被原样保留
	in := `prefix <faceType=5,faceId="99",ext="not-base64"> suffix`
	got := ParseEmojiText(in)
	if !strings.Contains(got, `<faceType=5,faceId="99",ext="not-base64">`) {
		t.Fatalf("expect raw fallback, got=%q", got)
	}
	if !strings.HasPrefix(got, "prefix ") || !strings.HasSuffix(got, " suffix") {
		t.Fatalf("text around emoji lost, got=%q", got)
	}
}

func TestParseEmojiText_AdjacentEmojis(t *testing.T) {
	// 多个表情紧邻，没有任何分隔字符
	in := makeNode(StickerTypeFace, "1", "A") +
		makeNode(StickerTypeFace, "2", "B") +
		makeNode(StickerTypeFace, "3", "C")
	got := ParseEmojiText(in)
	want := "[表情 A][表情 B][表情 C]"
	if got != want {
		t.Fatalf("got=%q want=%q", got, want)
	}
}

func TestParseEmojis_Empty(t *testing.T) {
	if es := ParseEmojis(""); es != nil {
		t.Fatalf("want nil, got %v", es)
	}
	if es := ParseEmojis("nothing here"); es != nil {
		t.Fatalf("want nil, got %v", es)
	}
}

func TestEmoji_Render(t *testing.T) {
	// 直接测试结构化对象的 Render
	ext := base64.StdEncoding.EncodeToString([]byte(`{"text":"派对"}`))
	e := parseEmoji(`<faceType=3,faceId="100",ext="` + ext + `">`)
	if got := e.Render(); got != "[超级表情 派对]" {
		t.Fatalf("got=%q", got)
	}
	// text 为空时 Render 返回空串
	empty := Emoji{FaceType: StickerTypeFace}
	if got := empty.Render(); got != "" {
		t.Fatalf("empty render should be empty, got=%q", got)
	}
}

func TestUnescapeJSONLiteral_DoubleEscaped(t *testing.T) {
	// 双重 JSON 转义会被逐层还原：
	//   \\u003c -> (step1: \\->\)  \u003c -> (step3: \u003c-><)  <
	// 这是实际接入场景下常见的"webhook 透传 + JSON.stringify 多次"行为，
	// 这里固化该行为，避免后续重构悄悄改变。
	got := unescapeJSONLiteral(`\\u003ctag\\u003e`)
	want := `<tag>`
	if got != want {
		t.Fatalf("got=%q want=%q", got, want)
	}
}

func TestUnescapeJSONLiteral_SingleLayer(t *testing.T) {
	if got := unescapeJSONLiteral(`\"`); got != `"` {
		t.Fatalf("got=%q want=%q", got, `"`)
	}
	if got := unescapeJSONLiteral(`\u003c`); got != "<" {
		t.Fatalf("got=%q want=%q", got, "<")
	}
}
