package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	desktopNotifyURLEnv   = "ANI_RSS_DESKTOP_NOTIFY_URL"
	desktopNotifyTokenEnv = "ANI_RSS_DESKTOP_NOTIFY_TOKEN"
	maxNotifyBodyBytes    = 5 << 20 // 5 MiB，允许附带 Base64 编码的番剧封面图
)

type notifyRequest struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Body     string `json:"body"`
	Silent   bool   `json:"silent"`
	Group    string `json:"group"`
	Image    string `json:"image"`
	URL      string `json:"url"`
}

type notifyResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// notifyBridge 在本机回环地址提供一次性 Token 鉴权的 HTTP 接口，供 ani-rss 通知插件触发桌面端系统通知。
type notifyBridge struct {
	url      string
	token    string
	server   *http.Server
	listener net.Listener
	sendFn   func(ctx context.Context, opts mygo.NotificationOptions, clickURL string) error
}

// startNotifyBridge 监听 127.0.0.1 随机空闲端口，并启动系统通知回调服务。
func startNotifyBridge(d *Desktop) (*notifyBridge, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("生成通知令牌失败：%w", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("监听本地通知端口失败：%w", err)
	}

	b := &notifyBridge{
		url:      "http://" + listener.Addr().String() + "/notify",
		token:    hex.EncodeToString(tokenBytes),
		listener: listener,
	}
	b.sendFn = func(ctx context.Context, opts mygo.NotificationOptions, clickURL string) error {
		return b.showSystemNotification(ctx, d, opts, clickURL)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/notify", b.handleNotify)
	b.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = b.server.Serve(listener)
	}()
	return b, nil
}

// env 返回注入给 ani-rss 子进程的环境变量。
func (b *notifyBridge) env() []string {
	if b == nil || b.url == "" || b.token == "" {
		return nil
	}
	return []string{
		desktopNotifyURLEnv + "=" + b.url,
		desktopNotifyTokenEnv + "=" + b.token,
	}
}

// close 优雅关闭本地通知监听服务。
func (b *notifyBridge) close() {
	if b == nil || b.server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = b.server.Shutdown(ctx)
}

func (b *notifyBridge) handleNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeNotifyJSON(w, http.StatusMethodNotAllowed, "仅支持 POST 请求")
		return
	}

	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		writeNotifyJSON(w, http.StatusUnauthorized, "缺少桌面端通知鉴权令牌")
		return
	}
	gotToken := strings.TrimSpace(strings.TrimPrefix(auth, prefix))
	if subtle.ConstantTimeCompare([]byte(gotToken), []byte(b.token)) != 1 {
		writeNotifyJSON(w, http.StatusUnauthorized, "桌面端通知鉴权令牌无效")
		return
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxNotifyBodyBytes+1))
	if err != nil {
		writeNotifyJSON(w, http.StatusBadRequest, "读取请求体失败")
		return
	}
	if len(bodyBytes) > maxNotifyBodyBytes {
		writeNotifyJSON(w, http.StatusRequestEntityTooLarge, "请求体过大")
		return
	}

	var req notifyRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		writeNotifyJSON(w, http.StatusBadRequest, "无效的 JSON 请求体")
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	req.Subtitle = strings.TrimSpace(req.Subtitle)
	req.Body = strings.TrimSpace(req.Body)
	req.Group = strings.TrimSpace(req.Group)
	req.URL = strings.TrimSpace(req.URL)
	if req.Title == "" && req.Body == "" {
		writeNotifyJSON(w, http.StatusBadRequest, "通知标题与正文不能同时为空")
		return
	}
	if req.Title == "" {
		req.Title = "ANI-RSS"
	}

	var imageBytes []byte
	if img := strings.TrimSpace(req.Image); img != "" {
		// 兼容带 data:image/...;base64, 前缀或纯 Base64 字符串
		if idx := strings.Index(img, ","); idx >= 0 && strings.HasPrefix(strings.ToLower(img[:idx]), "data:") {
			img = img[idx+1:]
		}
		decoded, decErr := base64.StdEncoding.DecodeString(img)
		if decErr == nil && len(decoded) > 0 {
			imageBytes = decoded
		}
	}

	opts := mygo.NotificationOptions{
		Title:    req.Title,
		Subtitle: req.Subtitle,
		Body:     req.Body,
		Silent:   req.Silent,
		Group:    req.Group,
		Image:    imageBytes,
	}

	if err := b.sendFn(r.Context(), opts, req.URL); err != nil {
		if errors.Is(err, mygo.ErrNotificationsDenied) {
			writeNotifyJSON(w, http.StatusForbidden, "系统通知权限被拒绝，请在系统设置中允许 ani-rss-desktop 发送通知")
			return
		}
		writeNotifyJSON(w, http.StatusInternalServerError, "发送系统通知失败："+err.Error())
		return
	}

	writeNotifyJSON(w, http.StatusOK, "ok")
}

func (b *notifyBridge) showSystemNotification(ctx context.Context, d *Desktop, opts mygo.NotificationOptions, clickURL string) error {
	if !mygo.NotificationsSupported() {
		return errors.New("当前系统环境不支持桌面通知")
	}
	n := mygo.NewNotification(opts)
	n.OnClick(func() {
		if strings.HasPrefix(clickURL, "http://") || strings.HasPrefix(clickURL, "https://") {
			_ = mygo.Shell.OpenExternal(clickURL)
			return
		}
		if d == nil {
			return
		}
		d.mu.Lock()
		win := d.mainWindow
		d.mu.Unlock()
		showWindow(win)
	})
	return n.ShowContext(ctx)
}

func writeNotifyJSON(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(notifyResponse{
		Code:    status,
		Message: message,
	})
}

func (d *Desktop) notifyEnv() []string {
	if d == nil || d.notify == nil {
		return nil
	}
	return d.notify.env()
}
