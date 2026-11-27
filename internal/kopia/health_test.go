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

// The calls a worker makes on its own connection: a fixed source name, maintenance, verify, stats, restore.
func TestClientMaintenanceVerifyRestore(t *testing.T) {
	if _, err := exec.LookPath("kopia"); err != nil {
		t.Skip("kopia not installed")
	}
	t.Setenv("KOPIA_PASSWORD", "")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx := context.Background()
	token := base64.RawURLEncoding.EncodeToString([]byte(
		`{"version":"1","storage":{"type":"filesystem","config":{"path":"` + t.TempDir() + `"}},"password":"pw"}`))
	if err := (Repo{ConfigFile: filepath.Join(t.TempDir(), "x.config")}).Create(ctx, token); err != nil {
		t.Fatal("create:", err)
	}
	r := Repo{ConfigFile: filepath.Join(t.TempDir(), "r.config")}
	if err := r.Connect(ctx, token); err != nil {
		t.Fatal("connect:", err)
	}
	if err := r.SetClient(ctx, "nuggets", "inst1"); err != nil {
		t.Fatal("set-client:", err)
	}
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("hello"), 0o600)
	m, err := r.Snapshot(ctx, src, nil)
	if err != nil {
		t.Fatal("snapshot:", err)
	}
	out, _ := r.run(ctx, "", "snapshot", "list", "--all")
	if !strings.Contains(string(out), "nuggets@inst1:"+src) {
		t.Fatalf("snapshot source isn't nuggets@inst1: %s", out)
	}

	if err := r.Maintain(ctx); err != nil {
		t.Fatal("maintain:", err)
	}
	if m, err := r.MaintenanceInfo(ctx); err != nil || m.Owner != "nuggets@inst1" || m.Schedule.NextFullMaintenance.IsZero() {
		t.Fatalf("after maintain: %+v, %v", m, err)
	}
	if err := r.Verify(ctx, 100); err != nil {
		t.Fatal("verify:", err)
	}
	if n, err := r.StoredSize(ctx); err != nil || n <= 0 {
		t.Fatalf("stored size %d, %v", n, err)
	}

	dir := t.TempDir()
	if err := r.Restore(ctx, m.ID+"/a.txt", filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal("restore file:", err)
	}
	if err := r.Restore(ctx, m.ID, filepath.Join(dir, "all")); err != nil {
		t.Fatal("restore dir:", err)
	}
	for _, p := range []string{"a.txt", "all/a.txt"} {
		if b, err := os.ReadFile(filepath.Join(dir, p)); err != nil || string(b) != "hello" {
			t.Fatalf("restored %s: %q, %v", p, b, err)
		}
	}
}
