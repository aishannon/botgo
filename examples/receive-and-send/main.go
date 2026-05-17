package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/tencent-connect/botgo"
	"github.com/tencent-connect/botgo/dto"
	"github.com/tencent-connect/botgo/dto/message"
	"github.com/tencent-connect/botgo/event"
	"github.com/tencent-connect/botgo/interaction/webhook"
	"github.com/tencent-connect/botgo/openapi"
	"github.com/tencent-connect/botgo/token"
	"golang.org/x/oauth2"
	"gopkg.in/yaml.v3"
)

const (
	host_ = "0.0.0.0"
	port_ = 9000
	path_ = "/qqbot"
)

// 启动模式
const (
	modeWebhook   = "webhook"
	modeWebsocket = "websocket"
	modeBoth      = "both"
)

// 消息处理器，持有 openapi 对象
var processor Processor

func main() {
	// 解析命令行参数：
	//   -appid    机器人 AppID（与 -secret 必须同时提供）
	//   -secret   机器人 AppSecret（与 -appid 必须同时提供）
	//   -config   配置文件路径，默认 config.yaml；当未通过 -appid/-secret 指定凭证时使用
	//   -mode     启动模式：webhook / websocket / both，默认 webhook
	//   -debug    是否开启 openapi debug 日志，默认 false
	var (
		flagAppID      string
		flagAppSecret  string
		flagConfigPath string
		flagMode       string
		flagDebug      bool
	)
	flag.StringVar(&flagAppID, "appid", "", "机器人 AppID，留空则从 -config 指定的配置文件读取")
	flag.StringVar(&flagAppSecret, "secret", "", "机器人 AppSecret，留空则从 -config 指定的配置文件读取")
	flag.StringVar(&flagConfigPath, "config", "config.yaml", "配置文件路径，仅在未通过 -appid/-secret 指定凭证时使用")
	flag.StringVar(&flagMode, "mode", modeWebhook,
		"启动模式：webhook(HTTP 回调) / websocket(长连接) / both(同时启动)")
	flag.BoolVar(&flagDebug, "debug", false, "是否开启 openapi debug 日志")
	flag.Parse()

	mode := strings.ToLower(strings.TrimSpace(flagMode))
	switch mode {
	case modeWebhook, modeWebsocket, modeBoth:
	default:
		log.Fatalf("invalid -mode %q, expect one of: %s / %s / %s",
			flagMode, modeWebhook, modeWebsocket, modeBoth)
	}

	credentials, err := loadCredentials(flagAppID, flagAppSecret, flagConfigPath)
	if err != nil {
		log.Fatalln("load credentials failed, err:", err)
	}
	log.Println("credentials:", credentials)
	tokenSource := token.NewQQBotTokenSource(credentials)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel() //释放刷新协程
	if err = token.StartRefreshAccessToken(ctx, tokenSource); err != nil {
		log.Fatalln(err)
	}
	// 初始化 openapi，正式环境
	api := botgo.NewOpenAPI(credentials.AppID, tokenSource).SetDebug(flagDebug)
	processor = Processor{api: api}
	// 注册处理函数，返回的 intents 用于 websocket 鉴权
	intents := event.RegisterHandlers(
		// ***********消息事件***********
		// 群@机器人消息事件
		GroupATMessageEventHandler(),
		GroupMessageEventHandler(),
		// C2C消息事件
		C2CMessageEventHandler(),
		// 频道@机器人事件
		ChannelATMessageEventHandler(),
	)

	switch mode {
	case modeWebhook:
		runWebhook(credentials)
	case modeWebsocket:
		if err := runWebsocket(ctx, api, tokenSource, intents); err != nil {
			log.Fatalln("run websocket failed, err:", err)
		}
	case modeBoth:
		// websocket 放后台跑，主协程跑 webhook 监听
		go func() {
			if err := runWebsocket(ctx, api, tokenSource, intents); err != nil {
				log.Fatalln("run websocket failed, err:", err)
			}
		}()
		runWebhook(credentials)
	}
}

// runWebhook 启动 HTTP 回调监听。
func runWebhook(credentials *token.QQBotCredentials) {
	http.HandleFunc(path_, func(writer http.ResponseWriter, request *http.Request) {
		webhook.HTTPHandler(writer, request, credentials)
	})
	addr := fmt.Sprintf("%s:%d", host_, port_)
	log.Printf("[webhook] listen on %s%s", addr, path_)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal("setup server fatal:", err)
	}
}

// runWebsocket 通过 SessionManager 启动长连接。
func runWebsocket(
	ctx context.Context,
	api openapi.OpenAPI,
	tokenSource oauth2.TokenSource,
	intents dto.Intent,
) error {
	apInfo, err := api.WS(ctx, nil, "")
	if err != nil {
		return fmt.Errorf("get websocket ap failed: %w", err)
	}
	log.Printf("[websocket] ap=%+v intents=0x%x", apInfo, intents)
	return botgo.NewSessionManager().Start(apInfo, tokenSource, &intents)
}

// loadCredentials 按以下优先级加载机器人凭证：
//  1. 当 appID 与 appSecret 同时通过命令行提供时，直接使用；
//  2. 否则从 configPath 指定的 YAML 配置文件中读取 appid / app_secret。
//
// 当只提供 appID 或 appSecret 之一时，视为参数错误。
func loadCredentials(appID, appSecret, configPath string) (*token.QQBotCredentials, error) {
	if appID != "" && appSecret != "" {
		return &token.QQBotCredentials{
			AppID:     appID,
			AppSecret: appSecret,
		}, nil
	}
	if appID != "" || appSecret != "" {
		return nil, fmt.Errorf("-appid 与 -secret 必须同时提供，或都留空改用 -config 指定的配置文件")
	}
	if configPath == "" {
		return nil, fmt.Errorf("未提供 -appid/-secret，且 -config 为空")
	}
	content, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read config file %q failed: %w", configPath, err)
	}
	credentials := &token.QQBotCredentials{}
	if err := yaml.Unmarshal(content, credentials); err != nil {
		return nil, fmt.Errorf("parse config file %q failed: %w", configPath, err)
	}
	if credentials.AppID == "" || credentials.AppSecret == "" {
		return nil, fmt.Errorf("config file %q 中 appid/app_secret 不能为空", configPath)
	}
	return credentials, nil
}

// ChannelATMessageEventHandler 实现处理 at 消息的回调
func ChannelATMessageEventHandler() event.ATMessageEventHandler {
	return func(event *dto.WSPayload, data *dto.WSATMessageData) error {
		input := strings.ToLower(message.ETLInput(data.Content))
		return processor.ProcessChannelMessage(input, data)
	}
}

// InteractionHandler 处理内联交互事件
func InteractionHandler() event.InteractionEventHandler {
	return func(event *dto.WSPayload, data *dto.WSInteractionData) error {
		fmt.Println(data)
		return processor.ProcessInlineSearch(data)
	}
}

// GroupATMessageEventHandler 实现处理 at 消息的回调
func GroupATMessageEventHandler() event.GroupATMessageEventHandler {
	return func(event *dto.WSPayload, data *dto.WSGroupMessageData) error {
		input := strings.ToLower(message.ETLInput(data.Content))
		return processor.ProcessGroupMessage(input, data)
	}
}

// GroupATMessageEventHandler 实现处理 at 消息的回调
func GroupMessageEventHandler() event.GroupMessageEventHandler {
	return func(event *dto.WSPayload, data *dto.WSGroupMessageData) error {
		input := strings.ToLower(message.ETLInput(data.Content))
		return processor.ProcessGroupMessage(input, data)
	}
}

// C2CMessageEventHandler 实现处理 at 消息的回调
func C2CMessageEventHandler() event.C2CMessageEventHandler {
	return func(event *dto.WSPayload, data *dto.WSC2CMessageData) error {
		return processor.ProcessC2CMessage(string(event.RawMessage), data)
	}
}

// C2CFriendEventHandler 实现处理好友关系变更的回调
func C2CFriendEventHandler() event.C2CFriendEventHandler {
	return func(event *dto.WSPayload, data *dto.WSC2CFriendData) error {
		fmt.Println(data)
		return processor.ProcessFriend(string(event.Type), data)
	}
}

// GuildEventHandler 处理频道事件
func GuildEventHandler() event.GuildEventHandler {
	return func(event *dto.WSPayload, data *dto.WSGuildData) error {
		fmt.Println(data)
		return nil
	}
}

// ChannelEventHandler 处理子频道事件
func ChannelEventHandler() event.ChannelEventHandler {
	return func(event *dto.WSPayload, data *dto.WSChannelData) error {
		fmt.Println(data)
		return nil
	}
}

// GuildMemberEventHandler 处理成员变更事件
func GuildMemberEventHandler() event.GuildMemberEventHandler {
	return func(event *dto.WSPayload, data *dto.WSGuildMemberData) error {
		fmt.Println(data)
		return nil
	}
}

// GuildDirectMessageHandler 处理频道私信事件
func GuildDirectMessageHandler() event.DirectMessageEventHandler {
	return func(event *dto.WSPayload, data *dto.WSDirectMessageData) error {
		fmt.Println(data)
		return nil
	}
}

// GuildMessageHandler 处理消息事件
func GuildMessageHandler() event.MessageEventHandler {
	return func(event *dto.WSPayload, data *dto.WSMessageData) error {
		fmt.Println(data)
		return nil
	}
}
