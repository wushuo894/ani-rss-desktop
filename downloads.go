package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	downloadClientMu   sync.Mutex
	cachedProxyAddr    string
	cachedProxyClient  *http.Client
	defaultProxyClient = &http.Client{Timeout: 20 * time.Minute}
)

// httpClientForProxy 按配置的下载代理返回复用的 HTTP 客户端；留空时沿用系统环境代理。
func httpClientForProxy(proxyAddr string) (*http.Client, error) {
	proxyAddr = strings.TrimSpace(proxyAddr)
	if proxyAddr == "" {
		return defaultProxyClient, nil
	}
	downloadClientMu.Lock()
	defer downloadClientMu.Unlock()
	if cachedProxyClient != nil && cachedProxyAddr == proxyAddr {
		return cachedProxyClient, nil
	}
	parsed, err := url.Parse(proxyAddr)
	if err != nil || parsed.Host == "" {
		return nil, errors.New("下载代理地址无效")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(parsed)
	cachedProxyAddr = proxyAddr
	cachedProxyClient = &http.Client{
		Timeout:   20 * time.Minute,
		Transport: transport,
	}
	return cachedProxyClient, nil
}

// downloadProxy 返回当前配置中用于拉取 JAR 与 JDK 的下载代理地址。
func (d *Desktop) downloadProxy() string {
	return strings.TrimSpace(d.GetSettings().DownloadProxy)
}

// remoteJSON 读取发行源的元数据，对响应体设置大小限制。
func (d *Desktop) remoteJSON(ctx context.Context, targetURL string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := d.remoteGet(ctx, targetURL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

// remoteGet 只接受成功的响应，避免将错误网页保存为安装文件。
func (d *Desktop) remoteGet(ctx context.Context, targetURL string) (*http.Response, error) {
	client, err := httpClientForProxy(d.downloadProxy())
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ani-rss-desktop")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("下载源返回 HTTP %d", res.StatusCode)
	}
	return res, nil
}

// errDownloadCanceled 表示用户主动取消下载，界面据此显示中性提示。
var errDownloadCanceled = errors.New("已取消下载")

type downloadProgress struct {
	desktop *Desktop
	total   int64
	current int64
	updated time.Time
	// 以约一秒为窗口统计速率，避免瞬时波动导致数字跳动。
	windowStart time.Time
	windowBytes int64
	speed       int64
}

// Write 累计下载字节数并统计速率，限制界面进度更新频率。
func (p *downloadProgress) Write(data []byte) (int, error) {
	p.current += int64(len(data))
	now := time.Now()
	if elapsed := now.Sub(p.windowStart); elapsed >= time.Second {
		p.speed = int64(float64(p.current-p.windowBytes) / elapsed.Seconds())
		p.windowStart, p.windowBytes = now, p.current
	}
	if now.Sub(p.updated) >= 150*time.Millisecond || p.current == p.total {
		p.desktop.mu.Lock()
		p.desktop.status.Received, p.desktop.status.Total, p.desktop.status.Speed = p.current, p.total, p.speed
		p.desktop.mu.Unlock()
		p.updated = now
	}
	return len(data), nil
}

// CancelDownload 取消进行中的下载；没有下载时不做任何事。
// 不经过 action 串行锁，因为下载本身正持有该锁。
func (d *Desktop) CancelDownload() {
	d.mu.Lock()
	cancel := d.cancelDownload
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// download 下载到临时位置，并核对发行源提供的大小和 SHA-256。
// 每次下载使用独立的可取消上下文，调用方负责清理所在的临时目录。
func (d *Desktop) download(url, path, digest string, size int64) error {
	const limit = 2 << 30
	digest = strings.TrimPrefix(strings.ToLower(digest), "sha256:")
	if _, err := hex.DecodeString(digest); len(digest) != 64 || err != nil || size <= 0 || size > limit {
		return errors.New("发行文件缺少有效的大小或 SHA-256")
	}
	ctx, cancel := context.WithCancel(d.ctx)
	defer cancel()
	d.mu.Lock()
	d.cancelDownload = cancel
	d.status.Cancelable = true
	d.mu.Unlock()
	defer func() {
		// 下载结束后进度回到不确定状态，后续的校验和解压不再显示下载数据。
		d.mu.Lock()
		d.cancelDownload = nil
		d.status.Cancelable = false
		d.status.Received, d.status.Total, d.status.Speed = 0, 0, 0
		d.mu.Unlock()
	}()
	// 用户取消时返回明确的提示，应用退出等其他原因保留原始错误。
	canceled := func(err error) error {
		if ctx.Err() != nil && d.ctx.Err() == nil {
			return errDownloadCanceled
		}
		return err
	}
	res, err := d.remoteGet(ctx, url)
	if err != nil {
		return canceled(err)
	}
	defer res.Body.Close()
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	checksum := sha256.New()
	progress := &downloadProgress{desktop: d, total: size, windowStart: time.Now()}
	written, err := io.Copy(io.MultiWriter(file, checksum, progress), io.LimitReader(res.Body, size+1))
	if err := errors.Join(err, file.Close()); err != nil {
		return canceled(err)
	}
	if written != size || hex.EncodeToString(checksum.Sum(nil)) != digest {
		return errors.New("文件大小或 SHA-256 校验失败")
	}
	return nil
}
