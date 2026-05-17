package qqbot

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"reflect"
	"strings"
)

// BotXMLName 用于在 struct tag 中标记额外配置（如长度限制等），与 MDStreamNodeDataTemplate 保持一致
const BotXMLName = "botcfg"

// botXMLCfg 根据 tag 配置对字段值做截断 / 补齐处理。
// 当前简单实现：tag 值若为正整数 N，则按 rune 截断到 N 个字符。
func botXMLCfg(tag, val string) string {
	if tag == "" || val == "" {
		return val
	}
	var n int
	if _, err := fmt.Sscanf(tag, "%d", &n); err == nil && n > 0 {
		if rs := []rune(val); len(rs) > n {
			return string(rs[:n])
		}
	}
	return val
}

// =============================================================================
// QQBotCmdInputTemplate 参考 MDStreamNodeDataTemplate 的实现
//
// 渲染示例：
//
//	<qqbot-cmd-input text="你好" show="hi" />
//
// 该模板用于在 markdown 消息中插入一个「点击即填入到输入框」的快捷指令组件。
// =============================================================================

// QQBotCmdInputTemplate qqbot-cmd-input 节点
type QQBotCmdInputTemplate struct {
	XMLName xml.Name `xml:"qqbot-cmd-input"`
	Show    string   `xml:"show,attr,omitempty"` // 点击后展示的文案（为空则复用 text）
	Text    string   `xml:"text,attr"`           // 点击后实际填入输入框的命令文本
}

// Marshal 序列化成 string；所有 string 字段会按 botcfg 截断后 url-encode，
// 与 MDStreamNodeDataTemplate 保持一致。
func (t *QQBotCmdInputTemplate) Marshal() string {
	encodeStringFields(t)
	xmlData, _ := xml.Marshal(t)
	xmlString := string(xmlData)
	// xml.Marshal 对无内容元素会输出 <tag ...></tag>，统一改为自闭合
	xmlString = strings.Replace(xmlString, "></qqbot-cmd-input>", "/>", 1)
	return xmlString + "\n"
}

// NewCmdInput 便捷构造：text 为命令文本，show 为展示文案（为空则复用 text）
func NewCmdInput(text, show string) *QQBotCmdInputTemplate {
	if show == "" {
		show = text
	}
	return &QQBotCmdInputTemplate{
		Text: text,
		Show: show,
	}
}

// =============================================================================
// QQBotCmdEnterTemplate
//
// 渲染示例：
//
//	<qqbot-cmd-enter text="hi">
//
// 与 qqbot-cmd-input 区别：点击后会「直接发送」该指令，而不是仅填入输入框。
// =============================================================================

// QQBotCmdEnterTemplate qqbot-cmd-enter 节点
type QQBotCmdEnterTemplate struct {
	XMLName xml.Name `xml:"qqbot-cmd-enter"`
	Text    string   `xml:"text,attr"` // 点击后实际发送的命令文本
}

// Marshal 序列化成 string；所有 string 字段会按 botcfg 截断后 url-encode
func (t *QQBotCmdEnterTemplate) Marshal() string {
	encodeStringFields(t)
	xmlData, _ := xml.Marshal(t)
	xmlString := string(xmlData)
	// xml.Marshal 对无内容元素会输出 <tag ...></tag>，统一改为自闭合
	xmlString = strings.Replace(xmlString, "></qqbot-cmd-enter>", "/>", 1)
	return xmlString + "\n"
}

// NewCmdEnter 便捷构造：text 为点击后发送的命令文本
func NewCmdEnter(text string) *QQBotCmdEnterTemplate {
	return &QQBotCmdEnterTemplate{
		Text: text,
	}
}

// =============================================================================
// QQBotAtUserTemplate
//
// 渲染示例：
//
//	<qqbot-at-user id="123456" />
//
// 用于在 markdown 消息中 @ 指定用户。id 为目标用户的 OpenID。
// =============================================================================

// QQBotAtUserTemplate qqbot-at-user 节点
type QQBotAtUserTemplate struct {
	XMLName xml.Name `xml:"qqbot-at-user"`
	ID      string   `xml:"id,attr"` // 被 @ 的用户ID
}

// Marshal 序列化成 string；所有 string 字段会按 botcfg 截断后 url-encode
func (t *QQBotAtUserTemplate) Marshal() string {
	encodeStringFields(t)
	xmlData, _ := xml.Marshal(t)
	xmlString := string(xmlData)
	// xml.Marshal 对无内容元素会输出 <tag ...></tag>，统一改为自闭合
	xmlString = strings.Replace(xmlString, "></qqbot-at-user>", "/>", 1)
	return xmlString + "\n"
}

// NewAtUser 便捷构造：id 为被 @ 用户的ID
func NewAtUser(id string) *QQBotAtUserTemplate {
	return &QQBotAtUserTemplate{
		ID: id,
	}
}

// =============================================================================
// 通用工具
// =============================================================================

// encodeStringFields 遍历结构体的 string 字段，按 botcfg 配置截断后 url-encode
func encodeStringFields(ptr interface{}) {
	v := reflect.ValueOf(ptr).Elem()
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if field.Kind() != reflect.String || !field.CanSet() {
			continue
		}
		val := field.String()
		if val == "" {
			continue
		}
		if tagValue, ok := t.Field(i).Tag.Lookup(BotXMLName); ok {
			val = botXMLCfg(tagValue, val)
		}
		field.SetString(url.QueryEscape(val))
	}
}
