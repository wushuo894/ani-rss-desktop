package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func createTestZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, content := range entries {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func createTestTarGz(t *testing.T, write func(*tar.Writer)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	write(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtractJDKZip(t *testing.T) {
	archive := createTestZip(t, map[string]string{
		"jdk-25/bin/java": "binary-data",
	})
	dest := t.TempDir()
	if err := extractJDK(archive, "jdk-25.zip", dest); err != nil {
		t.Fatalf("解压合法 ZIP 失败：%v", err)
	}
	body, err := os.ReadFile(filepath.Join(dest, "jdk-25", "bin", "java"))
	if err != nil || string(body) != "binary-data" {
		t.Fatalf("解压内容不匹配：body=%q err=%v", string(body), err)
	}
}

func TestExtractJDKZipRejectsTraversal(t *testing.T) {
	archive := createTestZip(t, map[string]string{
		"../escape.txt": "bad",
	})
	if err := extractJDK(archive, "bad.zip", t.TempDir()); err == nil {
		t.Fatal("包含 ../ 路径穿越的 ZIP 应被拒绝")
	}
}

func TestExtractJDKTarValidAndSafeSymlink(t *testing.T) {
	archive := createTestTarGz(t, func(tw *tar.Writer) {
		data := []byte("java-bin")
		_ = tw.WriteHeader(&tar.Header{
			Name:     "jdk-25/bin/java",
			Typeflag: tar.TypeReg,
			Mode:     0755,
			Size:     int64(len(data)),
		})
		_, _ = tw.Write(data)
		// 延迟创建的合法内部相对符号链接。
		_ = tw.WriteHeader(&tar.Header{
			Name:     "jdk-25/current-java",
			Typeflag: tar.TypeSymlink,
			Linkname: "bin/java",
		})
	})

	dest := t.TempDir()
	if err := extractJDK(archive, "jdk-25.tar.gz", dest); err != nil {
		t.Fatalf("解压合法 TAR.GZ 失败：%v", err)
	}
	body, err := os.ReadFile(filepath.Join(dest, "jdk-25", "current-java"))
	if err != nil || string(body) != "java-bin" {
		t.Fatalf("通过符号链接读取失败：body=%q err=%v", string(body), err)
	}
}

func TestExtractJDKTarRejectsEscapingSymlink(t *testing.T) {
	archive := createTestTarGz(t, func(tw *tar.Writer) {
		_ = tw.WriteHeader(&tar.Header{
			Name:     "jdk-25/evil",
			Typeflag: tar.TypeSymlink,
			Linkname: "../../etc/passwd",
		})
	})
	if err := extractJDK(archive, "evil.tar.gz", t.TempDir()); err == nil {
		t.Fatal("指向安装目录外部的符号链接应被拒绝")
	}
}
