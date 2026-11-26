package kopia

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckCreateConnect(t *testing.T) {
	if _, err := exec.LookPath("kopia"); err != nil {
		t.Skip("kopia not installed")
	}
	t.Setenv("KOPIA_PASSWORD", "")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	token := func(dir string) string {
		return base64.RawURLEncoding.EncodeToString([]byte(
			`{"version":"1","storage":{"type":"filesystem","config":{"path":"` + dir + `"}},"password":"pw"}`))
	}
	ctx := context.Background()
	throwaway := func() Repo { return Repo{ConfigFile: filepath.Join(t.TempDir(), "x.config")} }

	storage := t.TempDir()
	if ok, err := throwaway().Check(ctx, token(storage)); ok || err != nil {
		t.Fatal("empty storage: want not initialized, got", ok, err)
	}
	if err := throwaway().Create(ctx, token(storage)); err != nil {
		t.Fatal("create:", err)
	}
	if ok, err := throwaway().Check(ctx, token(storage)); !ok || err != nil {
		t.Fatal("after create: want initialized, got", ok, err)
	}
	if err := throwaway().Create(ctx, token(storage)); err == nil {
		t.Fatal("created over an existing repository")
	}
	if err := throwaway().Connect(ctx, token(storage)); err != nil {
		t.Fatal("connect:", err)
	}

	foreign := t.TempDir()
	// filesystem storage only sees *.f files as blobs
	os.WriteFile(filepath.Join(foreign, "stray.f"), []byte("x"), 0o600)
	if err := throwaway().Create(ctx, token(foreign)); err == nil {
		t.Fatal("created in non-empty storage")
	}
}
