package conf

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestConfigEnvOverride(t *testing.T) {
	t.Setenv("B221_DEV_JWT_SECRET", "x")

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	bc, cleanup, err := Load(filepath.Join(filepath.Dir(file), "..", "..", "configs"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	t.Cleanup(cleanup)

	if got := bc.GetAuth().GetDevSecret(); got != "x" {
		t.Fatalf("dev_secret = %q, want %q", got, "x")
	}
}
