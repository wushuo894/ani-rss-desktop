package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func testAbsDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func TestSettingsValidate(t *testing.T) {
	base := Settings{
		DataDir: testAbsDir(t),
		Port:    7789,
		Address: "0.0.0.0",
		MinHeap: 64,
		MaxHeap: 512,
		JVMArgs: []string{"-Dfoo=bar"},
	}

	if err := base.validate(); err != nil {
		t.Fatalf("合法配置校验失败：%v", err)
	}

	cases := []struct {
		name    string
		mutate  func(*Settings)
		wantErr bool
	}{
		{
			name:    "相对数据目录应报错",
			mutate:  func(s *Settings) { s.DataDir = "relative/dir" },
			wantErr: true,
		},
		{
			name:    "端口小于 1 应报错",
			mutate:  func(s *Settings) { s.Port = 0 },
			wantErr: true,
		},
		{
			name:    "端口大于 65535 应报错",
			mutate:  func(s *Settings) { s.Port = 70000 },
			wantErr: true,
		},
		{
			name:    "非法 IP 地址应报错",
			mutate:  func(s *Settings) { s.Address = "localhost" },
			wantErr: true,
		},
		{
			name:    "合法 IPv6 地址应通过",
			mutate:  func(s *Settings) { s.Address = "::1" },
			wantErr: false,
		},
		{
			name:    "最大堆小于初始堆应报错",
			mutate:  func(s *Settings) { s.MinHeap, s.MaxHeap = 512, 256 },
			wantErr: true,
		},
		{
			name:    "初始堆小于 1 应报错",
			mutate:  func(s *Settings) { s.MinHeap = 0 },
			wantErr: true,
		},
		{
			name:    "不以连字符开头的 JVM 参数应报错",
			mutate:  func(s *Settings) { s.JVMArgs = []string{"foo"} },
			wantErr: true,
		},
		{
			name:    "禁止覆盖 -jar 参数",
			mutate:  func(s *Settings) { s.JVMArgs = []string{"-jar"} },
			wantErr: true,
		},
		{
			name:    "合法 HTTP 下载代理应通过",
			mutate:  func(s *Settings) { s.DownloadProxy = "http://127.0.0.1:7890" },
			wantErr: false,
		},
		{
			name:    "合法 SOCKS5 下载代理应通过",
			mutate:  func(s *Settings) { s.DownloadProxy = "socks5://127.0.0.1:1080" },
			wantErr: false,
		},
		{
			name:    "不支持的代理协议应报错",
			mutate:  func(s *Settings) { s.DownloadProxy = "ftp://127.0.0.1:21" },
			wantErr: true,
		},
		{
			name:    "缺少主机的代理地址应报错",
			mutate:  func(s *Settings) { s.DownloadProxy = "http://" },
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := base
			s.JVMArgs = append([]string(nil), base.JVMArgs...)
			tc.mutate(&s)
			err := s.validate()
			if tc.wantErr && err == nil {
				t.Fatalf("预期返回错误，但通过校验：%+v", s)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("预期通过校验，但返回错误：%v", err)
			}
		})
	}
}

func TestSettingsServiceURL(t *testing.T) {
	cases := []struct {
		address string
		port    int
		want    string
	}{
		{"0.0.0.0", 7789, "http://127.0.0.1:7789"},
		{"::", 7789, "http://[::1]:7789"},
		{"127.0.0.1", 8080, "http://127.0.0.1:8080"},
		{"::1", 9090, "http://[::1]:9090"},
	}
	for _, tc := range cases {
		s := Settings{Address: tc.address, Port: tc.port}
		if got := s.serviceURL(); got != tc.want {
			t.Errorf("serviceURL(%s, %d) = %q, want %q", tc.address, tc.port, got, tc.want)
		}
	}
}

func TestWriteJSONAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	payload := map[string]any{"port": 7789, "swagger": true}

	if err := writeJSON(path, payload); err != nil {
		t.Fatalf("writeJSON 失败：%v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取写入结果失败：%v", err)
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		t.Fatalf("期望 JSON 以换行符结尾，实际：%q", string(raw))
	}
	// 确认没有遗留临时文件。
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取目录失败：%v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("目录中残留异常文件：%v", entries)
	}
	_ = runtime.GOOS
}
