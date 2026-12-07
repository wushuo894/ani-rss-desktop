package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// JDKRelease 是 Adoptium 为本机系统和架构提供的正式 JDK 版本。
// Runtime 与 java.version 格式一致，界面据此标注已安装的版本。
type JDKRelease struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Runtime string `json:"runtime"`
	Major   int    `json:"major"`
	archive temurinPackage
}

// GetJDKVersions 从 Adoptium 获取可下载的版本，界面直接使用这些选项。
func (d *Desktop) GetJDKVersions() ([]JDKRelease, error) { return temurinReleases(d.ctx) }

// temurinReleases 只列出符合最低 Java 版本要求且包含对应压缩包的正式发行版。
func temurinReleases(ctx context.Context) ([]JDKRelease, error) {
	system := runtime.GOOS
	if system == "darwin" {
		system = "mac"
	}
	arch := map[string]string{"amd64": "x64", "arm64": "aarch64"}[runtime.GOARCH]
	if arch == "" {
		return nil, errors.New("此 CPU 架构请使用手动添加")
	}
	url := fmt.Sprintf("https://api.adoptium.net/v3/assets/version/%%5B%d%%2C%%29?architecture=%s&image_type=jdk&jvm_impl=hotspot&os=%s&vendor=eclipse&release_type=ga&page_size=50", minJava, arch, system)
	var entries []struct {
		Name    string `json:"release_name"`
		Version struct {
			OpenJDK string `json:"openjdk_version"`
			Major   int    `json:"major"`
		} `json:"version_data"`
		Binaries []struct {
			Package temurinPackage `json:"package"`
		} `json:"binaries"`
	}
	if err := remoteJSON(ctx, url, &entries); err != nil {
		return nil, fmt.Errorf("读取 Temurin 版本失败：%w", err)
	}
	releases := make([]JDKRelease, 0, len(entries))
	for _, entry := range entries {
		for _, binary := range entry.Binaries {
			pkg := binary.Package
			if pkg.Link != "" && (strings.HasSuffix(pkg.Name, ".zip") || strings.HasSuffix(pkg.Name, ".tar.gz")) {
				releases = append(releases, JDKRelease{ID: entry.Name, Version: entry.Version.OpenJDK, Runtime: releaseRuntime(entry.Version.OpenJDK), Major: entry.Version.Major, archive: pkg})
				break
			}
		}
	}
	return releases, nil
}

// releaseRuntime 将 Adoptium 的 openjdk_version 转为 java.version 的格式，例如 25.0.1+8-LTS 对应 25.0.1。
func releaseRuntime(version string) string {
	if i := strings.IndexAny(version, "+-"); i >= 0 {
		return version[:i]
	}
	return version
}

// DiscoverJDKs 扫描新增的系统安装并保留用户已有的选用设置。
func (d *Desktop) DiscoverJDKs() error { return d.action("扫描本机 JDK", d.discoverJDKs) }

// jdkScanConcurrency 限制同时运行的 java 探测进程数量，避免扫描时占满 CPU。
const jdkScanConcurrency = 4

var (
	// defaultMacJVMDirs 是 macOS 上的系统级 JVM 目录，用户目录另行拼接 home。
	defaultMacJVMDirs = []string{"/Library/Java/JavaVirtualMachines", "/System/Library/Java/JavaVirtualMachines"}
	// defaultBrewPrefixes 是 Homebrew 的前缀，用来查找 keg-only 的 openjdk。
	defaultBrewPrefixes = []string{"/opt/homebrew", "/usr/local"}
	// defaultLinuxJVMDirs 是各发行版放置 JDK 的目录。
	defaultLinuxJVMDirs = []string{"/usr/lib/jvm", "/usr/lib64/jvm", "/usr/java", "/opt/java", "/opt/jdk"}
	// windowsJDKVendors 是各厂商在 Program Files 中使用的目录名。
	windowsJDKVendors = []string{"Java", "Eclipse Adoptium", "AdoptOpenJDK", "BellSoft", "Zulu", "Microsoft", "Amazon Corretto", "SapMachine", "GraalVM", "Semeru", "Liberica", "RedHat"}
)

// jdkScanEnv 汇总一次本机扫描所需的宿主信息，目录组集中在这里便于测试替换为临时目录。
type jdkScanEnv struct {
	goos        string
	home        string
	getenv      func(string) string
	lookPath    func(string) (string, error)
	macJavaHome func(context.Context) string
	// systemMacJVMDirs 是 macOS 的系统级 JVM 目录。
	systemMacJVMDirs []string
	// brewPrefixes 是 Homebrew 的安装前缀。
	brewPrefixes []string
	// systemLinuxJVMDirs 是 Linux 存放 JDK 的目录。
	systemLinuxJVMDirs []string
}

// newJDKScanEnv 读取当前进程的宿主信息，测试可替换以隔离真实系统目录。
var newJDKScanEnv = func() jdkScanEnv {
	home, _ := os.UserHomeDir()
	return jdkScanEnv{
		goos:               runtime.GOOS,
		home:               home,
		getenv:             os.Getenv,
		lookPath:           exec.LookPath,
		macJavaHome:        systemJavaHome,
		systemMacJVMDirs:   defaultMacJVMDirs,
		brewPrefixes:       defaultBrewPrefixes,
		systemLinuxJVMDirs: defaultLinuxJVMDirs,
	}
}

// systemJavaHome 在短超时内执行 java_home，作为 macOS 扫描的补充来源。
func systemJavaHome(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/libexec/java_home", "-F")
	// 同样限制 java_home 的输出管道等待，避免阻塞启动时的扫描。
	cmd.WaitDelay = jdkProbeWaitDelay
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// collectJDKCandidates 按固定顺序收集可能的 JDK 位置，此处不校验路径是否真的可运行。
func collectJDKCandidates(ctx context.Context, env jdkScanEnv) []string {
	candidates := make([]string, 0, 32)
	add := func(candidate string) {
		if candidate = strings.TrimSpace(candidate); candidate != "" {
			candidates = append(candidates, candidate)
		}
	}
	if env.getenv != nil {
		add(env.getenv("JAVA_HOME"))
		add(env.getenv("JDK_HOME"))
	}
	if env.lookPath != nil {
		// macOS 的 /usr/bin/java 只是提示安装的占位程序，不能当作 JDK 登记。
		if javaPath, err := env.lookPath("java"); err == nil && !(env.goos == "darwin" && isMacOSJavaStub(javaPath)) {
			add(javaPath)
		}
	}
	if env.home != "" {
		for _, dir := range []string{".jdks", ".gradle/jdks", ".sdkman/candidates/java", ".asdf/installs/java", ".local/share/mise/installs/java", ".jabba/jdk", ".jenv/versions"} {
			candidates = append(candidates, listJDKChildren(filepath.Join(env.home, filepath.FromSlash(dir)))...)
		}
	}
	switch env.goos {
	case "darwin":
		for _, dir := range env.systemMacJVMDirs {
			candidates = append(candidates, listJDKChildren(dir)...)
		}
		if env.home != "" {
			candidates = append(candidates, listJDKChildren(filepath.Join(env.home, "Library", "Java", "JavaVirtualMachines"))...)
		}
		for _, prefix := range env.brewPrefixes {
			candidates = append(candidates, listOpenJDKChildren(filepath.Join(prefix, "opt"))...)
			// Cellar 下先按包名筛选 openjdk，再展开一层版本目录。
			for _, pkg := range listOpenJDKChildren(filepath.Join(prefix, "Cellar")) {
				for _, version := range listJDKChildren(pkg) {
					candidates = append(candidates, kegJDKCandidates(version)...)
				}
			}
		}
		if env.macJavaHome != nil {
			add(env.macJavaHome(ctx))
		}
	case "linux":
		for _, dir := range env.systemLinuxJVMDirs {
			candidates = append(candidates, listJDKChildren(dir)...)
		}
	case "windows":
		for _, base := range windowsBaseDirs(env.getenv) {
			for _, vendor := range windowsJDKVendors {
				candidates = append(candidates, listJDKChildren(filepath.Join(base, vendor))...)
			}
		}
		if env.home != "" {
			candidates = append(candidates, scoopJDKCandidates(filepath.Join(env.home, "scoop", "apps"))...)
		}
	}
	return candidates
}

// listJDKChildren 列出目录中可见的子项。指向目录的符号链接会让 DirEntry.IsDir 返回 false，
// 因此这里同时接受目录与符号链接，交给 resolveJava 判断其中是否真的含有 java。
func listJDKChildren(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	children := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		children = append(children, filepath.Join(dir, name))
	}
	return children
}

// listOpenJDKChildren 只保留 Homebrew 中名为 openjdk 或 openjdk@版本 的包目录。
func listOpenJDKChildren(dir string) []string {
	var children []string
	for _, child := range listJDKChildren(dir) {
		name := filepath.Base(child)
		if name == "openjdk" || strings.HasPrefix(name, "openjdk@") {
			children = append(children, child)
		}
	}
	return children
}

// kegJDKCandidates 收集 Homebrew keg 中可直接解析的 JDK 目录。
// 部分 keg 把 JDK 放在 libexec/openjdk.jdk 下，只有存在的路径才加入候选。
func kegJDKCandidates(keg string) []string {
	candidates := []string{keg}
	for _, dir := range []string{filepath.Join(keg, "libexec", "openjdk.jdk", "Contents", "Home"), filepath.Join(keg, "libexec", "openjdk.jdk")} {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			candidates = append(candidates, dir)
		}
	}
	return candidates
}

// windowsBaseDirs 返回 Program Files 与用户程序目录，未设置的环境变量直接跳过。
func windowsBaseDirs(getenv func(string) string) []string {
	if getenv == nil {
		return nil
	}
	var bases []string
	for _, key := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if base := strings.TrimSpace(getenv(key)); base != "" {
			bases = append(bases, base)
		}
	}
	if local := strings.TrimSpace(getenv("LOCALAPPDATA")); local != "" {
		bases = append(bases, filepath.Join(local, "Programs"))
	}
	return bases
}

// scoopJDKCandidates 挑选 Scoop 中与 Java 相关的应用，优先使用 current 目录。
func scoopJDKCandidates(apps string) []string {
	var candidates []string
	for _, app := range listJDKChildren(apps) {
		if !isJavaAppDir(filepath.Base(app)) {
			continue
		}
		current := filepath.Join(app, "current")
		if info, err := os.Stat(current); err == nil && info.IsDir() {
			candidates = append(candidates, current)
			continue
		}
		candidates = append(candidates, listJDKChildren(app)...)
	}
	return candidates
}

// isJavaAppDir 判断 Scoop 应用目录名是否可能是 JDK。
func isJavaAppDir(name string) bool {
	name = strings.ToLower(name)
	if strings.Contains(name, "jdk") || strings.Contains(name, "java") {
		return true
	}
	for _, prefix := range []string{"temurin", "zulu", "liberica", "corretto", "sapmachine", "graalvm", "oraclejdk"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// isMacOSJavaStub 判断路径是否为 macOS 提供的占位程序而非真实 JDK。
func isMacOSJavaStub(javaPath string) bool {
	cleaned := path.Clean(strings.TrimSpace(javaPath))
	return cleaned == "/usr/bin/java" || strings.HasPrefix(cleaned, "/System/Library/Frameworks/JavaVM.framework/")
}

// discoverJDKs 扫描本机常见 JDK 安装位置，跳过桌面端托管目录与用户已忽略的路径。
func (d *Desktop) discoverJDKs() error {
	ctx, cancel := context.WithTimeout(d.ctx, 20*time.Second)
	defer cancel()
	env := newJDKScanEnv()
	data := d.snapshot()
	managed := managedJDKPrefixes(d.root)
	seen := make(map[string]bool)
	paths := make([]string, 0, 16)
	for _, candidate := range collectJDKCandidates(ctx, env) {
		// macOS 的占位程序在解析前后都要过滤，解析后可能才暴露出真实位置。
		if runtime.GOOS == "darwin" && isMacOSJavaStub(candidate) {
			continue
		}
		javaPath, err := resolveJava(candidate)
		if err != nil {
			continue
		}
		if runtime.GOOS == "darwin" && isMacOSJavaStub(javaPath) {
			continue
		}
		if slices.ContainsFunc(managed, func(prefix string) bool { return strings.HasPrefix(javaPath, prefix) }) {
			continue
		}
		key := jdkDedupeKey(javaPath)
		if seen[key] {
			continue
		}
		if slices.ContainsFunc(data.JDKs, func(jdk JDK) bool { return sameJavaPath(jdk.Java, javaPath) }) {
			continue
		}
		if slices.ContainsFunc(data.IgnoredJDKs, func(entry string) bool { return sameJavaPath(entry, javaPath) }) {
			continue
		}
		seen[key] = true
		paths = append(paths, javaPath)
	}
	count := len(data.JDKs)
	for _, jdk := range inspectJDKCandidates(ctx, paths) {
		jdk.Discovered = true
		data.JDKs = append(data.JDKs, jdk)
		if data.Settings.JDKID == "" && jdk.Usable {
			data.Settings.JDKID = jdk.ID
		}
	}
	if count == len(data.JDKs) {
		return nil
	}
	return d.save(data)
}

// inspectJDKCandidates 以受限并发探测候选路径，并按输入顺序返回成功的结果。
func inspectJDKCandidates(ctx context.Context, paths []string) []JDK {
	if len(paths) == 0 {
		return nil
	}
	type probe struct {
		jdk JDK
		ok  bool
	}
	results := make([]probe, len(paths))
	var wg sync.WaitGroup
	var next atomic.Int64
	for range min(jdkScanConcurrency, len(paths)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// 扫描超时后停止分配新的候选路径。
			for ctx.Err() == nil {
				index := int(next.Add(1)) - 1
				if index >= len(paths) {
					return
				}
				jdk, err := inspectJDK(ctx, paths[index])
				if err != nil {
					continue
				}
				results[index] = probe{jdk: jdk, ok: true}
			}
		}()
	}
	wg.Wait()
	found := make([]JDK, 0, len(paths))
	for _, item := range results {
		if item.ok {
			found = append(found, item.jdk)
		}
	}
	return found
}

// managedJDKPrefixes 返回桌面端托管目录前缀，并补充解析符号链接后的形式。
func managedJDKPrefixes(root string) []string {
	prefixes := []string{filepath.Join(root, "jdks") + string(filepath.Separator)}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		if resolved := filepath.Join(real, "jdks") + string(filepath.Separator); resolved != prefixes[0] {
			prefixes = append(prefixes, resolved)
		}
	}
	return prefixes
}

// jdkDedupeKey 与 sameJavaPath 保持一致：Windows 上忽略路径大小写。
func jdkDedupeKey(javaPath string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(javaPath)
	}
	return javaPath
}

// sameJavaPath 在 Windows 上按不区分大小写的方式比较可执行路径。
func sameJavaPath(a, b string) bool {
	return a == b || (runtime.GOOS == "windows" && strings.EqualFold(a, b))
}
