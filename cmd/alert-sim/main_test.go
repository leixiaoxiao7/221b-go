package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"

	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/encoding/protojson"
)

func TestAlertSim_KeyedMessages(t *testing.T) {
	c, err := kfake.NewCluster(kfake.NumBrokers(1), kfake.SeedTopics(1, "alerts.v1"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if err := run(join(c.ListenAddrs()), "alerts.v1", filepath.Join(repoRoot(t), "testdata", "scenario_mule.json")); err != nil {
		t.Fatal(err)
	}
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(c.ListenAddrs()...),
		kgo.ConsumeTopics("alerts.v1"),
		kgo.ConsumeStartOffset(kgo.NewOffset().AtStart()),
		kgo.FetchMaxWait(100*time.Millisecond),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var recs []*kgo.Record
	for len(recs) < 4 {
		fetches := cl.PollFetches(ctx)
		recs = append(recs, fetches.Records()...)
		if ctx.Err() != nil {
			break
		}
	}
	if len(recs) != 4 {
		t.Fatalf("records = %d, want 4", len(recs))
	}
	for _, rec := range recs {
		if string(rec.Key) != "bank-hk-01:HK001" {
			t.Fatalf("key = %q", rec.Key)
		}
		var alert v1.Alert
		if err := protojson.Unmarshal(rec.Value, &alert); err != nil {
			t.Fatalf("protojson: %v", err)
		}
		if alert.GetCaseKey() == "TH004" {
			t.Fatal("seed alert was produced")
		}
	}
}

func join(addrs []string) string {
	out := ""
	for i, a := range addrs {
		if i > 0 {
			out += ","
		}
		out += a
	}
	return out
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "testdata", "scenario_mule.json")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("testdata/scenario_mule.json not found")
		}
		dir = parent
	}
}
