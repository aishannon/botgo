package dto

// Message 消息结构体定义
type Message struct {
	// 消息ID
	ID string `json:"id,omitempty"`
	// 子频道ID
	ChannelID string `json:"channel_id,omitempty"`
	// 频道ID
	GuildID string `json:"guild_id,omitempty"`
	// 群ID
	GroupID string `json:"group_id,omitempty"`

	// 内容
	Content string `json:"content,omitempty"`
	// 发送时间
	Timestamp Timestamp `json:"timestamp,omitempty"`
	// 消息编辑时间
	EditedTimestamp Timestamp `json:"edited_timestamp,omitempty"`
	// 是否@all
	MentionEveryone bool `json:"mention_everyone,omitempty"`
	// 消息发送方
	Author *User `json:"author,omitempty"`
	// 消息发送方Author的member属性，只是部分属性
	Member *Member `json:"member,omitempty"`
	// 附件
	Attachments []*MessageAttachment `json:"attachments,omitempty"`
	// 结构化消息-embeds
	Embeds []*Embed `json:"embeds,omitempty"`
	// 消息中的提醒信息(@)列表
	Mentions []*User `json:"mentions,omitempty"`
	// ark 消息
	Ark *Ark `json:"ark,omitempty"`
	// 私信消息
	DirectMessage bool `json:"direct_message,omitempty"`
	// 子频道 seq，用于消息间的排序，seq 在同一子频道中按从先到后的顺序递增，不同的子频道之前消息无法排序
	SeqInChannel string `json:"seq_in_channel,omitempty"`
	// 引用的消息
	MessageReference *MessageReference `json:"message_reference,omitempty"`
	// 私信场景下，该字段用来标识从哪个频道发起的私信
	SrcGuildID string `json:"src_guild_id,omitempty"`
	// 上传富媒体文件后返回的文件信息。 注意以群或者C2C消息上传后， 同类型可以重复使用，不同类型需要不能使用。
	FileInfo []byte `json:"file_info,omitempty"`
	// 上传富媒体文件后的有效期, 单位:秒, 在有效期内可以重复使用。
	TTL uint `json:"ttl,omitempty"`
	// 消息场景描述
	MessageScene MessageScene `json:"message_scene,omitempty"`
}

// Embed 结构
type Embed struct {
	Title       string                `json:"title,omitempty"`
	Description string                `json:"description,omitempty"`
	Prompt      string                `json:"prompt"` // 消息弹窗内容，消息列表摘要
	Thumbnail   MessageEmbedThumbnail `json:"thumbnail,omitempty"`
	Fields      []*EmbedField         `json:"fields,omitempty"`
}

// MessageEmbedThumbnail embed 消息的缩略图对象
type MessageEmbedThumbnail struct {
	URL string `json:"url"`
}

// EmbedField Embed字段描述
type EmbedField struct {
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
}

// MessageAttachment 附件定义
type MessageAttachment struct {
	URL          string `json:"url,omitempty"`            // 附件下载地址
	FileName     string `json:"filename,omitempty"`       // 文件名
	Height       int    `json:"height,omitempty"`         // 高度（图片/视频）
	Size         int    `json:"size,omitempty"`           // 文件大小，单位：字节
	Width        int    `json:"width,omitempty"`          // 宽度（图片/视频）
	ContentType  string `json:"content_type,omitempty"`   // voice:语音, image/xxx: 图片 video/xxx: 视频
	VoiceWavURL  string `json:"voice_wav_url,omitempty"`  // 语音 wav 格式下载地址
	AsrReferText string `json:"asr_refer_text,omitempty"` // 语音 ASR 识别的参考文本
}

// MessageReactionUsers 消息表情表态用户列表
type MessageReactionUsers struct {
	Users  []*User `json:"users,omitempty"`
	Cookie string  `json:"cookie,omitempty"`
	IsEnd  bool    `json:"is_end,omitempty"`
}

// MessageScene 消息场景
type MessageScene struct {
	Source       string   `json:"source,omitempty"`        // 消息来源, realtime_voice: 实时通话场景, ai_search: AI搜索 其它默认为AIO消息
	CallbackData string   `json:"callback_data,omitempty"` // 回调数据
	Ext          []string `json:"ext,omitempty"`           // 消息扩展信息
}

// Message 群消息/C2C 消息结构体定义
type UserMessage struct {
	ID           string              `json:"id,omitempty"`            // 消息ID
	GroupID      string              `json:"group_id,omitempty"`      // 群ID
	Content      string              `json:"content,omitempty"`       // 内容
	Timestamp    Timestamp           `json:"timestamp,omitempty"`     // 发送时间
	Author       User                `json:"author,omitempty"`        // 消息发送方
	Mentions     []User              `json:"mentions,omitempty"`      // 消息中的提醒信息(@)列表
	Attachments  []MessageAttachment `json:"attachments,omitempty"`   // 附件
	MessageScene MessageScene        `json:"message_scene,omitempty"` // 消息场景信息
	ArkData      ARKData             `json:"ark_data,omitempty"`      // ARK消息类型
	MsgElements  []MsgElement        `json:"msg_elements,omitempty"`  // 消息元素
}

// AT附加消息/引用消息/合并转发消息
type MsgElement struct {
	MsgIdx      string              `json:"msg_idx,omitempty"`      //  消息索引ID
	Author      User                `json:"author,omitempty"`       // 消息生成用户
	MessageType UserMessageType     `json:"message_type,omitempty"` // 消息类型 3：ARK消息 102：合并转发消息：103：引用消息
	Content     string              `json:"content,omitempty"`      // 消息正文/摘要
	Attachments []MessageAttachment `json:"attachments,omitempty"`  // 消息附件信息
	ArkData     ARKData             `json:"ark_data,omitempty"`     // ARK消息类型
	MsgElements []MsgElement        `json:"msg_elements,omitempty"` // 引用消息，合并转发消息等内容。
}

// ARKData ARK消息类型
type ARKData struct {
	Prompt  string            `json:"prompt,omitempty"`   // ARK消息中的prompt信息.
	ArkType string            `json:"ark_type,omitempty"` // ark消息类型
	ArkName string            `json:"ark_name,omitempty"` // ark消息类型对应的中文名
	Fields  map[string]string `json:"fields,omitempty"`   // ARK消息信息字段信息
}

type UserMessageType int32

const (
	UserMessageType_ARK UserMessageType = 3 // ark消息
)
