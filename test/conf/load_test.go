package conf_test

import (
	"testing"
	
	"github.com/leixiaoxiao7/221b-go/internal/conf"
)

func TestLoad_NotExists(t *testing.T) {
	t.Setenv("B221_DEV_SECRET", "fake")
	dir := t.TempDir()
	_, cleanup, err := conf.Load(dir)
	if err != nil {
		t.Fatalf("Load should tolerate missing config: %v", err)
	}
	cleanup()
}
