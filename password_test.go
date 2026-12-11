package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestReplacePassword(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.v2.json")

	initial := `{
  "apiKey": "keep-this-key",
  "tokenId": "old-token-id",
  "customFlag": true,
  "login": {
    "username": "admin",
    "password": "old-password-hash",
    "isDefault": true,
    "extra": 42
  }
}`
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatalf("写入测试配置失败：%v", err)
	}

	if err := replacePassword(path, "newuser", "secret123"); err != nil {
		t.Fatalf("replacePassword 失败：%v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取更新后的配置失败：%v", err)
	}

	var parsed struct {
		APIKey     string `json:"apiKey"`
		TokenID    string `json:"tokenId"`
		CustomFlag bool   `json:"customFlag"`
		Login      struct {
			Username  string `json:"username"`
			Password  string `json:"password"`
			IsDefault bool   `json:"isDefault"`
			Extra     int    `json:"extra"`
		} `json:"login"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("解析更新后的配置失败：%v", err)
	}

	if parsed.APIKey != "keep-this-key" || !parsed.CustomFlag || parsed.Login.Extra != 42 {
		t.Fatalf("未能完整保留原有配置字段：%+v", parsed)
	}
	if parsed.Login.Username != "newuser" {
		t.Fatalf("用户名未更新：got %q", parsed.Login.Username)
	}
	if want := passwordMD5("secret123"); parsed.Login.Password != want {
		t.Fatalf("密码摘要不匹配：got %q, want %q", parsed.Login.Password, want)
	}
	if parsed.Login.IsDefault {
		t.Fatal("预期 isDefault 被置为 false")
	}
	if parsed.TokenID == "old-token-id" {
		t.Fatal("预期 tokenId 被刷新以使旧会话失效")
	}
	uuidV4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidV4.MatchString(parsed.TokenID) {
		t.Fatalf("刷新后的 tokenId 不是合法 UUID v4：%q", parsed.TokenID)
	}
}

func TestReplacePasswordMissingLogin(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.v2.json")
	if err := os.WriteFile(path, []byte(`{"apiKey":"abc"}`), 0600); err != nil {
		t.Fatalf("写入测试配置失败：%v", err)
	}
	if err := replacePassword(path, "admin", "123456"); err == nil {
		t.Fatal("缺少 login 字段时预期返回错误")
	}
}
