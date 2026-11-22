package radix_test_test

import (
	"context"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

func TestSearch_KindsWhitelist(t *testing.T) {
	b := testkit.NewBiz(t)
	_, err := b.Radix.Search(context.Background(), radix.SearchQuery{Name: "张伟", Kinds: []string{"foo"}})
	if errs.Reason(err) != errs.ReasonInvalidArgument {
		t.Fatalf("err = %v", err)
	}
}

func TestSearch_EmptyIsValid(t *testing.T) {
	b := testkit.NewBiz(t)
	hits, err := b.Radix.Search(context.Background(), radix.SearchQuery{Name: "张伟", Kinds: []string{"sanction"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("hits = %+v", hits)
	}
}

func TestSearch_HitHasSource(t *testing.T) {
	b := testkit.NewBiz(t)
	hits, err := b.Radix.Search(context.Background(), radix.SearchQuery{Name: "Lucky Star Trading Ltd", Kinds: []string{"company", "sanction"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].HitID != "H-77" || hits[0].Source == "" || hits[0].SourceID == "" {
		t.Fatalf("hits = %+v", hits)
	}
	if hits[0].SourceID != "SAN-GDH-001" {
		t.Fatalf("source_id = %s", hits[0].SourceID)
	}
}

func TestSearch_UnavailableNotEmpty(t *testing.T) {
	b := testkit.NewBiz(t)
	hits, err := b.Radix.Search(context.Background(), radix.SearchQuery{Name: "UNAVAILABLE_TRIGGER", Kinds: []string{"sanction"}})
	if errs.Reason(err) != errs.ReasonRadixUnavailable {
		t.Fatalf("hits=%v err=%v", hits, err)
	}
}

func TestAdoptHit_CreatesEvidence(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	ack, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-1"))
	if err != nil {
		t.Fatal(err)
	}
	ev, err := b.Radix.AdoptHit(ctx, ack.CaseID, "H-77")
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "hit" || ev.Status != "adopted" || ev.RefID != "SAN-GDH-001" {
		t.Fatalf("evidence = %+v", ev)
	}
	events, err := b.Store.ListAll(ctx, b.Sc.Tenant, ack.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, event := range events {
		if event.Type == "evidence.added" && event.Payload["kind"] == "hit" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("hit evidence events = %d", n)
	}
}

func TestAdoptHit_NotFound(t *testing.T) {
	b := testkit.NewBiz(t)
	_, err := b.Radix.AdoptHit(testkit.AnalystContext(b.Sc.Tenant), "case-1", "H-404")
	if errs.Reason(err) != errs.ReasonHitNotFound {
		t.Fatalf("err = %v", err)
	}
}
