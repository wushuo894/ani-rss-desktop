package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var releaseCache struct {
	mu      sync.Mutex
	etag    string
	release jarRelease
	hasData bool
}

type jarRelease struct {
	Version     string
	URL         string
	Digest      string
	Size        int64
	Notes       string
	PublishedAt string
}

type UpdateInfo struct {
	Current     string `json:"current"`
	Latest      string `json:"latest"`
	Available   bool   `json:"available"`
	Notes       string `json:"notes"`
	PublishedAt string `json:"publishedAt"`
}

// latestRelease 读取项目的正式发行版及其 JAR 校验信息。
// 使用 ETag 条件请求缓存，命中 304 Not Modified 时不计入 GitHub 匿名限流配额。
func (d *Desktop) latestRelease(ctx context.Context) (jarRelease, error) {
	const targetURL = "https://api.github.com/repos/wushuo894/ani-rss/releases/latest"
	client, err := httpClientForProxy(d.downloadProxy())
	if err != nil {
		return jarRelease{}, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return jarRelease{}, err
	}
	req.Header.Set("User-Agent", "ani-rss-desktop")
	req.Header.Set("Accept", "application/vnd.github+json")

	releaseCache.mu.Lock()
	cachedETag := releaseCache.etag
	cachedRelease := releaseCache.release
	hasCached := releaseCache.hasData
	releaseCache.mu.Unlock()
	if cachedETag != "" && hasCached {
		req.Header.Set("If-None-Match", cachedETag)
	}

	res, err := client.Do(req)
	if err != nil {
		return jarRelease{}, fmt.Errorf("读取 ani-rss 发行版本失败：%w", err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusNotModified && hasCached {
		return cachedRelease, nil
	}
	if res.StatusCode != http.StatusOK {
		return jarRelease{}, fmt.Errorf("读取 ani-rss 发行版本失败：下载源返回 HTTP %d", res.StatusCode)
	}

	var release struct {
		Tag         string `json:"tag_name"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&release); err != nil {
		return jarRelease{}, fmt.Errorf("读取 ani-rss 发行版本失败：%w", err)
	}
	for _, asset := range release.Assets {
		if asset.Name == "ani-rss.jar" {
			parsed := jarRelease{
				Version:     strings.TrimPrefix(release.Tag, "v"),
				URL:         asset.URL,
				Digest:      asset.Digest,
				Size:        asset.Size,
				Notes:       strings.TrimSpace(release.Body),
				PublishedAt: release.PublishedAt,
			}
			if etag := strings.TrimSpace(res.Header.Get("ETag")); etag != "" {
				releaseCache.mu.Lock()
				releaseCache.etag = etag
				releaseCache.release = parsed
				releaseCache.hasData = true
				releaseCache.mu.Unlock()
			}
			return parsed, nil
		}
	}
	return jarRelease{}, errors.New("发行版中缺少 ani-rss.jar")
}

// CheckUpdate 返回当前版本与 GitHub 最新正式版本，并同步界面徽标。
func (d *Desktop) CheckUpdate() (UpdateInfo, error) {
	release, err := d.latestRelease(d.ctx)
	if err != nil {
		return UpdateInfo{}, err
	}
	current := d.GetStatus().Version
	info := UpdateInfo{
		Current:     current,
		Latest:      release.Version,
		Available:   newerVersion(release.Version, current),
		Notes:       release.Notes,
		PublishedAt: release.PublishedAt,
	}
	d.setUpdate(info.Available, release.Version)
	return info, nil
}

const (
	updateCheckDelay    = 30 * time.Second // 启动后先等一会儿再首查，避开启动高峰。
	updateCheckInterval = 4 * time.Hour    // 之后每 4 小时检查一次。
)

// backgroundCheck 后台常驻：启动 30 秒后首查，之后每 4 小时检查一次，支持随上下文优雅退出。
func (d *Desktop) backgroundCheck() {
	checkOnce := func() {
		release, err := d.latestRelease(d.ctx)
		if err != nil {
			// 应用退出或网络失败不更新徽标，下个周期再试。
			if d.ctx.Err() == nil {
				log.Printf("后台检查 ani-rss 更新失败：%v", err)
			}
			return
		}
		d.setUpdate(newerVersion(release.Version, d.GetStatus().Version), release.Version)
	}

	delay := time.NewTimer(updateCheckDelay)
	defer delay.Stop()
	select {
	case <-d.ctx.Done():
		return
	case <-delay.C:
	}
	checkOnce()

	ticker := time.NewTicker(updateCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-d.ctx.Done():
			return
		case <-ticker.C:
			checkOnce()
		}
	}
}

// setUpdate 把检查结果写入界面状态（徽标）。
func (d *Desktop) setUpdate(available bool, latest string) {
	d.mu.Lock()
	d.status.UpdateAvailable = available
	d.status.LatestVersion = latest
	d.mu.Unlock()
}

// Update 校验下载文件，再串行执行停机、替换和必要的回滚。
func (d *Desktop) Update() error {
	return d.action("更新 ani-rss", func() error {
		release, err := d.latestRelease(d.ctx)
		if err != nil {
			return err
		}
		if !newerVersion(release.Version, d.GetStatus().Version) {
			return nil
		}
		staged, version, err := d.stageJar(release)
		if err != nil {
			return err
		}
		defer os.Remove(staged)

		wasActive := d.active()
		if err := d.stop(); err != nil {
			return err
		}
		previous, err := d.replaceJar(staged)
		if err != nil {
			if wasActive {
				return errors.Join(err, d.start())
			}
			return err
		}
		d.setVersion(version)
		// 装上的就是最新版，清掉徽标并落盘，避免重启后误报。
		d.setUpdate(false, version)
		if !wasActive {
			// 服务原本已停止，校验和替换完成后即可清理旧 JAR。
			d.removeJarBackup()
			return nil
		}
		if err := d.startReady(); err != nil {
			_ = d.stop()
			if previous == "" {
				return err
			}
			if restoreErr := d.restoreJar(previous); restoreErr != nil {
				return errors.Join(err, restoreErr)
			}
			return errors.Join(fmt.Errorf("新版启动失败，已恢复旧 JAR：%w", err), d.start())
		}
		return nil
	})
}

// startReady 等候新 Java 就绪，使更新能感知启动失败。
func (d *Desktop) startReady() error {
	if err := d.start(); err != nil {
		return err
	}
	d.mu.Lock()
	run := d.proc
	message := d.status.Message
	d.mu.Unlock()
	if run == nil {
		return fmt.Errorf("服务启动失败：%s", message)
	}
	select {
	case err := <-run.ready:
		return err
	case <-d.ctx.Done():
		return d.ctx.Err()
	}
}

// replaceJar 留下一份旧版，替换失败时恢复原路径。
func (d *Desktop) replaceJar(staged string) (string, error) {
	backup := d.jar() + ".bak"
	if err := os.Rename(d.jar(), backup); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		backup = ""
	}
	if err := os.Rename(staged, d.jar()); err != nil {
		if backup != "" {
			return "", errors.Join(err, os.Rename(backup, d.jar()))
		}
		return "", err
	}
	return backup, nil
}

// removeJarBackup 在停止状态下替换成功或新版服务就绪后清理旧 JAR。
func (d *Desktop) removeJarBackup() {
	if err := os.Remove(d.jar() + ".bak"); err != nil && !errors.Is(err, os.ErrNotExist) {
		d.appendLog([]byte(fmt.Sprintf("\n清理旧版 JAR 备份失败：%v\n", err)))
	}
}

// stageJar 下载并确认 Spring Boot 构建元数据与发行标签一致。
func (d *Desktop) stageJar(release jarRelease) (string, string, error) {
	stage, err := os.MkdirTemp(d.root, ".jar-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(stage)
	path := filepath.Join(stage, "ani-rss.jar")
	if err := d.download(release.URL, path, release.Digest, release.Size); err != nil {
		return "", "", err
	}
	version, err := jarVersion(path)
	if err != nil {
		return "", "", err
	}
	if version != release.Version {
		return "", "", fmt.Errorf("JAR 版本 %s 与发行版本 %s 不符", version, release.Version)
	}
	temp, err := os.CreateTemp(d.root, ".update-*.jar")
	if err != nil {
		return "", "", err
	}
	if err := temp.Close(); err != nil {
		os.Remove(temp.Name())
		return "", "", err
	}
	if err := os.Rename(path, temp.Name()); err != nil {
		os.Remove(temp.Name())
		return "", "", err
	}
	return temp.Name(), version, nil
}

// jarVersion 读取 JAR 内 Spring Boot build-info，无需运行 Java。
func jarVersion(path string) (string, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	for _, name := range []string{"BOOT-INF/classes/META-INF/build-info.properties", "META-INF/build-info.properties", "META-INF/MANIFEST.MF"} {
		entry, err := reader.Open(name)
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(entry, 64<<10))
		entry.Close()
		if err != nil {
			return "", err
		}
		for line := range strings.SplitSeq(string(body), "\n") {
			for _, prefix := range []string{"build.version=", "Implementation-Version:"} {
				if value, ok := strings.CutPrefix(line, prefix); ok {
					return strings.TrimSpace(value), nil
				}
			}
		}
	}
	return "", errors.New("JAR 缺少版本信息")
}

// newerVersion 比较项目使用的数字版本号，避免覆盖更新的本地版本。
func newerVersion(latest, current string) bool {
	if current == "" {
		return latest != ""
	}
	left := strings.Split(strings.SplitN(latest, "-", 2)[0], ".")
	right := strings.Split(strings.SplitN(current, "-", 2)[0], ".")
	for i := 0; i < max(len(left), len(right)); i++ {
		part := func(parts []string) int {
			if i >= len(parts) {
				return 0
			}
			n, _ := strconv.Atoi(parts[i])
			return n
		}
		if a, b := part(left), part(right); a != b {
			return a > b
		}
	}
	return strings.Contains(current, "-") && !strings.Contains(latest, "-")
}

// jar 返回由桌面端管理的发行 JAR 路径。
func (d *Desktop) jar() string { return filepath.Join(d.root, "ani-rss.jar") }

// setVersionFromJar 读取本地版本，用于重启或还原备份后同步界面。
func (d *Desktop) setVersionFromJar() {
	version, _ := jarVersion(d.jar())
	d.setVersion(version)
}

// setVersion 更新界面中的已安装版本。
func (d *Desktop) setVersion(version string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status.Version = version
}
