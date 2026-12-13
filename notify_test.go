package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/egoist/mygo"
)

func TestNotifyBridge(t *testing.T) {
	bridge, err := startNotifyBridge(nil)
	if err != nil {
		t.Fatalf("启动通知桥接失败: %v", err)
	}
	defer bridge.close()

	var gotOpts mygo.NotificationOptions
	var gotURL string
	var mockErr error
	bridge.sendFn = func(_ context.Context, opts mygo.NotificationOptions, clickURL string) error {
		gotOpts = opts
		gotURL = clickURL
		return mockErr
	}

	// 1. 缺少令牌应返回 401
	resp, err := http.Post(bridge.url, "application/json", bytes.NewBufferString(`{"title":"test","body":"hi"}`))
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("期望 401，实际 %d", resp.StatusCode)
	}

	// 2. 携带正确令牌与封面图应成功透传
	imgRaw := []byte("fake-png-bytes")
	payload, _ := json.Marshal(notifyRequest{
		Title:    "葬送的芙莉莲",
		Subtitle: "下载完成",
		Body:     "第 01 集已完成下载",
		Silent:   true,
		Group:    "ani-rss",
		Image:    base64.StdEncoding.EncodeToString(imgRaw),
		URL:      "http://127.0.0.1:7789",
	})
	req, _ := http.NewRequest(http.MethodPost, bridge.url, bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+bridge.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", resp.StatusCode)
	}
	if gotOpts.Title != "葬送的芙莉莲" || gotOpts.Subtitle != "下载完成" || gotOpts.Body != "第 01 集已完成下载" || !gotOpts.Silent || gotOpts.Group != "ani-rss" {
		t.Fatalf("通知参数不匹配: %+v", gotOpts)
	}
	if !bytes.Equal(gotOpts.Image, imgRaw) {
		t.Fatalf("图片解码不匹配")
	}
	if gotURL != "http://127.0.0.1:7789" {
		t.Fatalf("点击链接不匹配: %s", gotURL)
	}

	// 3. 系统通知权限被拒绝应返回 403
	mockErr = mygo.ErrNotificationsDenied
	req2, _ := http.NewRequest(http.MethodPost, bridge.url, bytes.NewBufferString(`{"title":"test","body":"hi"}`))
	req2.Header.Set("Authorization", "Bearer "+bridge.token)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("期望 403，实际 %d", resp2.StatusCode)
	}
}
