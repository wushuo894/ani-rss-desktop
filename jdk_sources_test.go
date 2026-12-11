package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReleaseRuntime(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"25.0.1+8-LTS", "25.0.1"},
		{"25+36", "25"},
		{"25.0.2-ea", "25.0.2"},
		{"25.0.2", "25.0.2"},
	}
	for _, tc := range cases {
		if got := releaseRuntime(tc.in); got != tc.want {
			t.Errorf("releaseRuntime(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsMacOSJavaStub(t *testing.T) {
	if !isMacOSJavaStub("/usr/bin/java") {
		t.Fatal("预期 /usr/bin/java 被识别为 macOS 占位程序")
	}
	if !isMacOSJavaStub("/System/Library/Frameworks/JavaVM.framework/Versions/Current/Commands/java") {
		t.Fatal("预期 JavaVM.framework 下的路径被识别为占位程序")
	}
	if isMacOSJavaStub("/opt/homebrew/opt/openjdk/bin/java") {
		t.Fatal("Homebrew JDK 不应被误判为占位程序")
	}
}

func TestIsJavaAppDir(t *testing.T) {
	for _, name := range []string{"temurin25-jdk", "zulu-jdk", "openjdk25", "corretto25", "oraclejdk"} {
		if !isJavaAppDir(name) {
			t.Errorf("预期 %q 被识别为 Java 应用目录", name)
		}
	}
	for _, name := range []string{"git", "nodejs", "python", "7zip"} {
		if isJavaAppDir(name) {
			t.Errorf("不应将 %q 误判为 Java 应用目录", name)
		}
	}
}

func TestCollectJDKCandidatesMacOS(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	sysJVM := filepath.Join(root, "Library", "Java", "JavaVirtualMachines")
	brew := filepath.Join(root, "homebrew")

	sdkmanJDK := filepath.Join(home, ".sdkman", "candidates", "java", "25-tem")
	sysJDK := filepath.Join(sysJVM, "temurin-25.jdk")
	brewOpt := filepath.Join(brew, "opt", "openjdk@25")
	brewOther := filepath.Join(brew, "opt", "openssl@3")
	for _, dir := range []string{sdkmanJDK, sysJDK, brewOpt, brewOther} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}

	env := jdkScanEnv{
		goos: "darwin",
		home: home,
		getenv: func(key string) string {
			if key == "JAVA_HOME" {
				return "/custom/java/home"
			}
			return ""
		},
		lookPath: func(string) (string, error) {
			// macOS 占位程序应被过滤掉。
			return "/usr/bin/java", nil
		},
		macJavaHome:      func(context.Context) string { return "/mac/java_home" },
		systemMacJVMDirs: []string{sysJVM},
		brewPrefixes:     []string{brew},
	}

	got := collectJDKCandidates(context.Background(), env)
	for _, want := range []string{"/custom/java/home", sdkmanJDK, sysJDK, brewOpt, "/mac/java_home"} {
		if !slices.Contains(got, want) {
			t.Errorf("候选列表缺少 %q，实际：%v", want, got)
		}
	}
	if slices.Contains(got, "/usr/bin/java") {
		t.Errorf("macOS 占位程序 /usr/bin/java 不应出现在候选列表中")
	}
	if slices.Contains(got, brewOther) {
		t.Errorf("非 openjdk 的 Homebrew 包 %q 不应出现在候选列表中", brewOther)
	}
}
