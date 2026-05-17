// Package message 提供 QQ 机器人消息文本的辅助处理工具。
//
// 主要用于把消息文本中带有富表情节点的内容渲染成人类可读字符串，
// 或解析成结构化对象供调用方进一步处理。
//
// 富表情节点的结构示例（以单个尖括号包裹、逗号分隔的 K=V 列表）：
//
//	<faceType=1,faceId="14",ext="eyJ0ZXh0Ijoi5b6u56yRIn0=">
//	<faceType=2,faceId="1",ext="eyJ0ZXh0Ijoi5pKH5Zi0In0=">
//
// 其中：
//   - faceType：表情类型（数值，无引号），见 StickerType
//   - faceId  ：表情 ID（字符串，带引号）
//   - ext     ：base64(json) 形式的扩展字段，json 内含 "text" 字段为可读文案
//
// 注意：节点内属性的顺序不固定，并非标准 XML，因此不能直接用 encoding/xml 解析。
package message

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// StickerType 表示表情类型（faceType 字段值）。
type StickerType int

// 表情类型常量。与服务端 faceType 对应。
const (
	StickerTypeFace      StickerType = 1 // 小黄脸
	StickerTypeEmoji     StickerType = 2 // 普通 EMOJI
	StickerTypeAnimated  StickerType = 3 // 超级表情
	StickerTypePurchased StickerType = 4 // 商城表情
	StickerTypeSmall     StickerType = 5 // 小表情
	StickerTypeImage     StickerType = 6 // 图片 gif 表情
)

// stickerPrefixes 维护各表情类型在渲染时使用的可读前缀。
//
// 渲染最终形态为 "[<prefix> <text>]"，例如：
//
//	StickerTypeFace      -> [表情 微笑]
//	StickerTypeEmoji     -> [emoji 😊]
//	StickerTypeAnimated  -> [超级表情 派对]
//	StickerTypePurchased -> [商城表情 ...]
//	StickerTypeSmall     -> [小表情 ...]
//	StickerTypeImage     -> [图片表情 ...]
//
// 未在表中的类型会回退到 defaultStickerPrefix。
var stickerPrefixes = map[StickerType]string{
	StickerTypeFace:      "表情",
	StickerTypeEmoji:     "emoji",
	StickerTypeAnimated:  "超级表情",
	StickerTypePurchased: "商城表情",
	StickerTypeSmall:     "小表情",
	StickerTypeImage:     "图片表情",
}

const defaultStickerPrefix = "表情"

// Prefix 返回该类型在渲染时使用的可读前缀。
// 对未知类型回退到 "表情"，保证调用方拿到的字符串始终非空。
func (t StickerType) Prefix() string {
	if p, ok := stickerPrefixes[t]; ok {
		return p
	}
	return defaultStickerPrefix
}

// Valid 报告该类型是否为已知类型。
func (t StickerType) Valid() bool {
	_, ok := stickerPrefixes[t]
	return ok
}

// String 实现 fmt.Stringer，便于日志输出。
func (t StickerType) String() string {
	if p, ok := stickerPrefixes[t]; ok {
		return fmt.Sprintf("%s(%d)", p, int(t))
	}
	return fmt.Sprintf("StickerType(%d)", int(t))
}

// 正则集合。
//
// 设计要点：
//  1. emojiNodeRegexp 只负责"框出一段疑似表情节点"——即 `<...>` 形态、
//     且内部一定出现 `faceType=数字`。这样可以容忍 faceType / faceId / ext
//     的任意排列顺序，而不必把所有排列写进同一个正则里。
//  2. 节点内部各属性各自由独立的正则提取，互不干扰，便于扩展新属性。
var (
	emojiNodeRegexp = regexp.MustCompile(`<[^<>]*?faceType=\d+[^<>]*?>`)
	faceTypeRegexp  = regexp.MustCompile(`faceType=(\d+)`)
	faceIDRegexp    = regexp.MustCompile(`faceId="([^"]*)"`)
	extAttrRegexp   = regexp.MustCompile(`ext="([^"]+)"`)
)

// Emoji 表情节点的结构化解析结果。
type Emoji struct {
	Raw      string            // 原始标签字符串，例如 `<faceType=1,faceId="14",ext="...">`
	FaceType StickerType       // faceType 属性值；解析失败为 0
	FaceID   string            // faceId 属性值；解析失败为空串
	Ext      map[string]string // ext 属性 base64 解码后再 json 解码得到的 KV
}

// Text 返回 ext 中的 "text" 字段（即官方下发的表情可读文案）。
// 如果不存在则返回空串。
func (e Emoji) Text() string {
	if e.Ext == nil {
		return ""
	}
	return e.Ext["text"]
}

// Render 把单个表情渲染为 "[<prefix> <text>]"。
// 如果 text 为空（缺失 ext 或 ext 中无 text 字段），返回空串。
func (e Emoji) Render() string {
	text := e.Text()
	if text == "" {
		return ""
	}
	return fmt.Sprintf("[%s %s]", e.FaceType.Prefix(), text)
}

// ParseEmojiText 把 content 中的富表情节点替换成 "[<prefix> <text>]" 形式的人类可读文本。
// prefix 由 faceType 决定，详见 StickerType.Prefix。
//
// 输入既支持原始字符串，也支持外层 JSON 转义后的字符串
// （形如 \u003c... \u003e、\\、\"），会先做一次 JSON 字面量反转义。
//
// 解析失败的表情节点会原样保留，避免静默丢失信息。
func ParseEmojiText(content string) string {
	content = unescapeJSONLiteral(content)

	indexes := emojiNodeRegexp.FindAllStringIndex(content, -1)
	if len(indexes) == 0 {
		return content
	}

	var b strings.Builder
	b.Grow(len(content))

	last := 0
	for _, idx := range indexes {
		start, end := idx[0], idx[1]
		if start > last {
			b.WriteString(content[last:start])
		}
		raw := content[start:end]
		if rendered := parseEmoji(raw).Render(); rendered != "" {
			b.WriteString(rendered)
		} else {
			// 解析失败保留原文，便于排查
			b.WriteString(raw)
		}
		last = end
	}
	if last < len(content) {
		b.WriteString(content[last:])
	}
	return b.String()
}

// ParseEmojis 仅返回 content 中所有表情节点的结构化解析结果，不修改原文本。
func ParseEmojis(content string) []Emoji {
	content = unescapeJSONLiteral(content)
	matches := emojiNodeRegexp.FindAllString(content, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]Emoji, 0, len(matches))
	for _, m := range matches {
		out = append(out, parseEmoji(m))
	}
	return out
}

// unescapeJSONLiteral 还原一次 JSON 字面量级别的转义。
//
// 顺序非常关键：必须先把 \\ 还原成 \，否则后续 \u003c 等转义里的反斜杠会被先处理掉。
func unescapeJSONLiteral(s string) string {
	// 1. \\ -> \
	s = strings.ReplaceAll(s, `\\`, `\`)
	// 2. \" -> "
	s = strings.ReplaceAll(s, `\"`, `"`)
	// 3. \u003c / \u003e -> < / >
	s = strings.ReplaceAll(s, `\u003c`, "<")
	s = strings.ReplaceAll(s, `\u003e`, ">")
	return s
}

// parseEmoji 从单个表情节点字符串里抽取 faceType / faceId / ext。
func parseEmoji(raw string) Emoji {
	e := Emoji{Raw: raw}

	if m := faceTypeRegexp.FindStringSubmatch(raw); len(m) == 2 {
		// 忽略错误：正则已限定 \d+，理论上不会失败
		if v, err := strconv.Atoi(m[1]); err == nil {
			e.FaceType = StickerType(v)
		}
	}
	if m := faceIDRegexp.FindStringSubmatch(raw); len(m) == 2 {
		e.FaceID = m[1]
	}
	if m := extAttrRegexp.FindStringSubmatch(raw); len(m) == 2 {
		if decoded, err := base64.StdEncoding.DecodeString(m[1]); err == nil {
			ext := map[string]string{}
			if err := json.Unmarshal(decoded, &ext); err == nil {
				e.Ext = ext
			}
		}
	}
	return e
}
