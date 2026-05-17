// Package uploader 提供群/C2C 富媒体文件的发送能力。
//
// 业务场景：
//   - 输入本地文件路径、文件类型、目标会话（群/C2C），即可发送富媒体消息。
//   - 文件大小 < 10 MiB：直接以二进制内容（FileData）走 RichMediaMessage 接口发送。
//   - 文件大小 >= 10 MiB：先调用分片上传预处理拿到 upload_id 与分片信息，
//     并发上传每个分片到预签名 URL，逐片调用「分片上传完成上报」接口，
//     最后再用 upload_id 组装 RichMediaMessage 发送消息。
//
// 群与 C2C 共用同一份上传/分片 / 发送流水线，仅在 target 上做派发。
package uploader

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/tencent-connect/botgo/dto"
	"github.com/tencent-connect/botgo/openapi"
	"github.com/tencent-connect/botgo/openapi/options"
)

// 阈值与默认参数。
const (
	// SmallFileThreshold 小于该阈值的文件直接走 FileData 上传（10 MiB）。
	SmallFileThreshold int64 = 10 * 1024 * 1024
	// MD510MSize 用于计算分片上传预处理 md5_10m 字段的字节数。
	// 与服务端约定为 10002432 Bytes。
	MD510MSize int64 = 10002432
	// DefaultConcurrency 当后台未下发并发数时使用的默认值。
	DefaultConcurrency = 4
	// DefaultPartUploadTimeout 单个分片 PUT 的最大耗时。
	DefaultPartUploadTimeout = 60 * time.Second
)

// HTTPDoer 抽象 http 客户端，便于测试或自定义。
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Target 描述发送目标（群或 C2C）。
//
// 通过 Kind 判断走哪个 API，从而在群与 C2C 间复用上传/发送流水线。
type Target struct {
	Kind    TargetKind // group 或 c2c
	ID      string     // group_id 或 user_id
	MsgID   string     // 被动消息回复的 msg_id（可选）
	EventID string     // 被动消息回复的 event_id（可选）
}

// TargetKind 目标类型。
type TargetKind int

const (
	// TargetGroup 群消息
	TargetGroup TargetKind = 1
	// TargetC2C C2C 消息
	TargetC2C TargetKind = 2
)

// Group 构造群目标。msgID 为被动消息要回复的 msg_id；主动消息可传空字符串。
func Group(groupID, msgID string) Target {
	return Target{Kind: TargetGroup, ID: groupID, MsgID: msgID}
}

// C2C 构造 C2C 目标。msgID 为被动消息要回复的 msg_id；主动消息可传空字符串。
func C2C(userID, msgID string) Target {
	return Target{Kind: TargetC2C, ID: userID, MsgID: msgID}
}

// Request 上传 + 发送消息所需参数。
type Request struct {
	FileName  string       // 文件名（必填）
	LocalPath string       // 本地路径（必填）
	FileType  dto.FileType // 文件类型（图片/视频/语音/文件）

	// Concurrency 分片并发上传的最大并发数，<=0 时取后台 UploadConfig 或 DefaultConcurrency。
	Concurrency int
}

// Uploader 是 OpenAPI + http 客户端的组合，可作为长生命周期对象复用。
type Uploader struct {
	api  openapi.OpenAPI
	http HTTPDoer
}

// New 创建 Uploader，api 必填。
func New(api openapi.OpenAPI) *Uploader {
	return &Uploader{
		api: api,
		http: &http.Client{
			Timeout: DefaultPartUploadTimeout,
		},
	}
}

// WithHTTPClient 自定义分片上传时使用的 http 客户端。
func (u *Uploader) WithHTTPClient(c HTTPDoer) *Uploader {
	if c != nil {
		u.http = c
	}
	return u
}

// Upload 是入口方法：根据文件大小自动选择小文件直传或分片上传。
//
// 返回服务端最终生成的消息对象（与 PostGroupMessage / PostC2CMessage 一致）。
func (u *Uploader) Upload(ctx context.Context, target Target, req Request,
	opt ...options.Option) (*dto.Message, error) {
	if err := validate(target, req); err != nil {
		return nil, err
	}

	info, err := os.Stat(req.LocalPath)
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("local path is directory: %s", req.LocalPath)
	}

	// 小文件：直接读全量并以 FileData 走富媒体消息。
	if info.Size() < SmallFileThreshold {
		data, err := os.ReadFile(req.LocalPath)
		if err != nil {
			return nil, fmt.Errorf("read file: %w", err)
		}
		return u.sendRichMedia(ctx, target, &dto.RichMediaMessage{
			FileType: req.FileType,
			FileName: req.FileName,
			FileData: data,
		}, opt...)
	}

	// 大文件：分片申请 → 并发分片上传 → 完成上报 → 富媒体消息发送。
	uploadID, err := u.uploadByParts(ctx, target, req, info.Size(), opt...)
	if err != nil {
		return nil, err
	}
	return u.sendRichMedia(ctx, target, &dto.RichMediaMessage{
		FileType: req.FileType,
		FileName: req.FileName,
		UploadID: uploadID,
	}, opt...)
}

// uploadByParts 完成分片上传并返回 upload_id。
func (u *Uploader) uploadByParts(ctx context.Context, target Target, req Request, size int64,
	opt ...options.Option) (string, error) {
	prepareReq, err := buildPrepareReq(req, size)
	if err != nil {
		return "", err
	}

	prepareRsp, err := u.prepare(ctx, target, prepareReq, opt...)
	if err != nil {
		return "", fmt.Errorf("upload prepare: %w", err)
	}
	if prepareRsp == nil || prepareRsp.UploadID == "" {
		return "", errors.New("upload prepare: empty upload_id in response")
	}
	// 服务端可能直接返回已秒传完成的状态（无 parts），此时 upload_id 已可用。
	if len(prepareRsp.Parts) == 0 {
		return prepareRsp.UploadID, nil
	}

	concurrency := pickConcurrency(req.Concurrency, prepareRsp.UploadConfig)
	if err := u.uploadAllParts(ctx, target, req.LocalPath, prepareRsp, concurrency, opt...); err != nil {
		return "", err
	}
	return prepareRsp.UploadID, nil
}

// uploadAllParts 并发上传所有分片，并对每个分片完成后调用 UploadPartFinish。
func (u *Uploader) uploadAllParts(ctx context.Context, target Target, localPath string,
	rsp *dto.UploadPrepareRsp, concurrency int, opt ...options.Option) error {
	g, gctx := errgroup.WithContext(ctx)
	sem := make(chan struct{}, concurrency)

	// 多 goroutine 共享同一个文件句柄时，每个分片用 ReadAt 自带 offset，无需互斥。
	f, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	for _, p := range rsp.Parts {
		part := p // 显式逃逸到当前迭代
		select {
		case sem <- struct{}{}:
		case <-gctx.Done():
			return gctx.Err()
		}

		g.Go(func() error {
			defer func() { <-sem }()
			return u.uploadOnePart(gctx, target, f, rsp, part, opt...)
		})
	}
	return g.Wait()
}

// uploadOnePart 上传单个分片：读取片段 → PUT 到 presigned_url → 上报完成。
func (u *Uploader) uploadOnePart(ctx context.Context, target Target, f *os.File,
	rsp *dto.UploadPrepareRsp, part *dto.UploadPart, opt ...options.Option) error {
	if part == nil {
		return errors.New("nil part info")
	}
	if part.PresignedURL == "" {
		return fmt.Errorf("part %d: empty presigned_url", part.Index)
	}

	blockSize := part.BlockSize
	if blockSize == 0 {
		blockSize = rsp.BlockSize
	}
	if blockSize == 0 {
		return fmt.Errorf("part %d: zero block_size", part.Index)
	}

	// 分片在文件中的偏移量：part.Index 从 1 开始。
	offset := int64(part.Index-1) * int64(blockSize)
	buf := make([]byte, blockSize)
	n, err := f.ReadAt(buf, offset)
	if err != nil && err != io.EOF {
		return fmt.Errorf("read part %d: %w", part.Index, err)
	}
	buf = buf[:n]

	if err := u.putPart(ctx, part.PresignedURL, buf); err != nil {
		return fmt.Errorf("put part %d: %w", part.Index, err)
	}

	finishReq := &dto.UploadPartFinishReq{
		UploadID:  rsp.UploadID,
		PartIndex: part.Index,
		BlockSize: uint64(n),
		MD5:       md5Hex(buf),
	}
	if _, err := u.partFinish(ctx, target, finishReq, opt...); err != nil {
		return fmt.Errorf("part finish %d: %w", part.Index, err)
	}
	return nil
}

// putPart 将单个分片以 HTTP PUT 上传到预签名 URL。
func (u *Uploader) putPart(ctx context.Context, url string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(body))

	resp, err := u.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// 读取一小段响应体，便于排查
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(b))
	}
	// 必须排空 body，连接才能复用。
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// =============================================================================
// 群/C2C 共用的派发层
// =============================================================================

func (u *Uploader) prepare(ctx context.Context, target Target, req *dto.UploadPrepareReq,
	opt ...options.Option) (*dto.UploadPrepareRsp, error) {
	switch target.Kind {
	case TargetGroup:
		return u.api.PostGroupUploadPrepare(ctx, target.ID, req, opt...)
	case TargetC2C:
		return u.api.PostC2CUploadPrepare(ctx, target.ID, req, opt...)
	default:
		return nil, fmt.Errorf("unsupported target kind: %d", target.Kind)
	}
}

func (u *Uploader) partFinish(ctx context.Context, target Target, req *dto.UploadPartFinishReq,
	opt ...options.Option) (*dto.UploadPartFinishRsp, error) {
	switch target.Kind {
	case TargetGroup:
		return u.api.PostGroupUploadPartFinish(ctx, target.ID, req, opt...)
	case TargetC2C:
		return u.api.PostC2CUploadPartFinish(ctx, target.ID, req, opt...)
	default:
		return nil, fmt.Errorf("unsupported target kind: %d", target.Kind)
	}
}

func (u *Uploader) sendRichMedia(ctx context.Context, target Target, msg *dto.RichMediaMessage,
	opt ...options.Option) (*dto.Message, error) {
	// 关联被动消息回复字段
	if msg.EventID == "" {
		msg.EventID = target.EventID
	}
	if msg.MsgID == "" {
		msg.MsgID = target.MsgID
	}

	switch target.Kind {
	case TargetGroup:
		return u.api.PostGroupMessage(ctx, target.ID, msg, opt...)
	case TargetC2C:
		return u.api.PostC2CMessage(ctx, target.ID, msg, opt...)
	default:
		return nil, fmt.Errorf("unsupported target kind: %d", target.Kind)
	}
}

// =============================================================================
// 工具函数
// =============================================================================

func validate(target Target, req Request) error {
	if target.ID == "" {
		return errors.New("target id is empty")
	}
	if target.Kind != TargetGroup && target.Kind != TargetC2C {
		return fmt.Errorf("invalid target kind: %d", target.Kind)
	}
	if req.LocalPath == "" {
		return errors.New("local path is empty")
	}
	if req.FileType == 0 {
		return errors.New("file type is required")
	}
	return nil
}

// buildPrepareReq 计算 md5 / sha1 / md5_10m 等元信息以构造分片申请请求。
//
// 实现策略：单次顺序扫描整个文件即可同时算出 3 种摘要：
//   - 前 MD510MSize 字节同时喂给 md5_10m、md5_full、sha1_full 三个 hasher；
//   - 之后剩余字节只喂给 md5_full、sha1_full。
func buildPrepareReq(req Request, size int64) (*dto.UploadPrepareReq, error) {
	f, err := os.Open(req.LocalPath)
	if err != nil {
		return nil, fmt.Errorf("open file for hashing: %w", err)
	}
	defer f.Close()

	md5Full := md5.New()
	sha1Full := sha1.New()
	md5First10M := md5.New()

	// 第一阶段：前 10M 同时写入三个 hasher
	first10MWriter := io.MultiWriter(md5Full, sha1Full, md5First10M)
	if _, err := io.Copy(first10MWriter, io.LimitReader(f, MD510MSize)); err != nil {
		return nil, fmt.Errorf("hash first 10m: %w", err)
	}
	// 第二阶段：剩余部分只写入全量 hasher
	if _, err := io.Copy(io.MultiWriter(md5Full, sha1Full), f); err != nil {
		return nil, fmt.Errorf("hash remaining: %w", err)
	}

	fileName := req.FileName
	if fileName == "" {
		fileName = filepath.Base(req.LocalPath)
	}
	return &dto.UploadPrepareReq{
		FileType: req.FileType,
		FileSize: uint64(size),
		FileName: fileName,
		MD5:      hex.EncodeToString(md5Full.Sum(nil)),
		SHA1:     hex.EncodeToString(sha1Full.Sum(nil)),
		MD510M:   hex.EncodeToString(md5First10M.Sum(nil)),
	}, nil
}

func md5Hex(b []byte) string {
	h := md5.Sum(b)
	return hex.EncodeToString(h[:])
}

// pickConcurrency 选择最终的并发数：
//   - 调用方显式指定时优先使用调用方值；
//   - 否则使用服务端 UploadConfig.Concurrency；
//   - 仍不可用时取 DefaultConcurrency。
func pickConcurrency(reqConcurrency int, cfg *dto.UploadConfig) int {
	if reqConcurrency > 0 {
		return reqConcurrency
	}
	if cfg != nil && cfg.Concurrency > 0 {
		return int(cfg.Concurrency)
	}
	return DefaultConcurrency
}
