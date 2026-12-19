package archive

import (
	"archive/tar"
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestSafeExtractPath(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "extract")

	valid := []string{"hello.txt", "a/b/c.txt", "./sub/file.lua", "dir\\file.txt"}
	for _, name := range valid {
		if _, err := safeExtractPath(dst, name); err != nil {
			t.Fatalf("expected valid path %q, got error: %v", name, err)
		}
	}

	unsafe := []string{
		"../evil.txt",
		"a/../../evil.txt",
		"/etc/passwd",
		`\Windows\System32\evil.dll`,
		`C:\evil.txt`,
		"bad\x00name.txt",
	}
	for _, name := range unsafe {
		if got, err := safeExtractPath(dst, name); err == nil {
			t.Fatalf("expected unsafe path %q to be rejected, got %q", name, got)
		}
	}
}

func TestZipSlipBlockedOnExtract(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "evil.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("../escaped.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("pwned"))
	_ = zw.Close()
	_ = f.Close()

	dstDir := filepath.Join(tmp, "out")
	rc, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()

	h := &zipReaderHandle{rc: rc}
	if _, err := h.extractTo(dstDir); err == nil {
		t.Fatal("expected Zip-Slip extraction to fail")
	}
	if _, err := os.Stat(filepath.Join(tmp, "escaped.txt")); !os.IsNotExist(err) {
		t.Fatal("evil file escaped destination directory")
	}
}

func TestTarSlipBlockedOnExtract(t *testing.T) {
	tmp := t.TempDir()
	tarPath := filepath.Join(tmp, "evil.tar")
	f, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(f)
	payload := []byte("pwned")
	hdr := &tar.Header{
		Name:     "../escaped_tar.txt",
		Mode:     0o644,
		Size:     int64(len(payload)),
		Typeflag: tar.TypeReg,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write(payload)
	_ = tw.Close()
	_ = f.Close()

	dstDir := filepath.Join(tmp, "out")
	if _, err := extractTarTo(tarPath, dstDir); err == nil {
		t.Fatal("expected TAR traversal extraction to fail")
	}
	if _, err := os.Stat(filepath.Join(tmp, "escaped_tar.txt")); !os.IsNotExist(err) {
		t.Fatal("evil tar file escaped destination directory")
	}
}
