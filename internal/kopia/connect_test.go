package kopia

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestConnectCreatesEmptyAndRefusesForeignData(t *testing.T) {
	if _, err := exec.LookPath("kopia"); err != nil {
		t.Skip("kopia not installed")
	}
	if testing.Short() {
		t.Skip("waits for the post-create reconnect")
	}
	t.Setenv("KOPIA_PASSWORD", "")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	token := func(dir string) string {
		return base64.RawURLEncoding.EncodeToString([]byte(
			`{"version":"1","storage":{"type":"filesystem","config":{"path":"` + dir + `"}},"password":"pw"}`))
	}
	ctx := context.Background()

	empty := t.TempDir()
	r := Repo{ConfigFile: filepath.Join(t.TempDir(), "r.config")}
	if err := r.Connect(ctx, token(empty)); err != nil {
		t.Fatal("empty storage:", err)
	}
	if _, err := os.Stat(filepath.Join(empty, "kopia.repository.f")); err != nil {
		t.Fatal("no repository created:", err)
	}
	if err := r.Connect(ctx, token(empty)); err != nil {
		t.Fatal("repeat:", err)
	}

	foreign := t.TempDir()
	// filesystem storage only sees *.f files as blobs
	os.WriteFile(filepath.Join(foreign, "stray.f"), []byte("x"), 0o600)
	err := Repo{ConfigFile: filepath.Join(t.TempDir(), "f.config")}.Connect(ctx, token(foreign))
	if err == nil || !strings.Contains(err.Error(), "existing data") {
		t.Fatal("want refusal of non-empty storage, got", err)
	}
	if _, err := os.Stat(filepath.Join(foreign, "kopia.repository.f")); err == nil {
		t.Fatal("wrote a repository into non-empty storage")
	}
}
