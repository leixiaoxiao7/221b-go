package adler_test_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

func TestOpenOrAppend_NewCaseCreated(t *testing.T) {
	b := testkit.NewBiz(t)
	ack, err := b.Adler.OpenOrAppend(context.Background(), b.Sc.Alert("AL-1"))
	if err != nil {
		t.Fatal(err)
	}
	if ack.Outcome != "created" || ack.CaseID != "case-1" {
		t.Fatalf("ack = %+v", ack)
	}
	c, err := b.Store.Get(context.Background(), b.Sc.Tenant, ack.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != model.StateNew || len(c.Evidence) != 1 {
		t.Fatalf("case = %+v", c)
	}
	evs, err := b.Store.ListAll(context.Background(), b.Sc.Tenant, ack.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasTypes(evs, "case.created", "evidence.added") {
		t.Fatalf("events = %+v", typesOf(evs))
	}
}

func TestOpenOrAppend_DuplicateAlertIdempotent(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := context.Background()
	first, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-1"))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := b.Store.Get(ctx, b.Sc.Tenant, first.CaseID)
	evBefore, _ := b.Store.ListAll(ctx, b.Sc.Tenant, first.CaseID)
	second, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-1"))
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Fatalf("ack = %+v, want %+v", second, first)
	}
	after, _ := b.Store.Get(ctx, b.Sc.Tenant, first.CaseID)
	evAfter, _ := b.Store.ListAll(ctx, b.Sc.Tenant, first.CaseID)
	if len(after.Evidence) != len(before.Evidence) || len(evAfter) != len(evBefore) {
		t.Fatalf("evidence %d->%d events %d->%d", len(before.Evidence), len(after.Evidence), len(evBefore), len(evAfter))
	}
}

func TestOpenOrAppend_SameKeyAppended(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := context.Background()
	first, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-1"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-2"))
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != "appended" || second.CaseID != first.CaseID {
		t.Fatalf("ack = %+v, first %s", second, first.CaseID)
	}
}

func TestOpenOrAppend_DedupScopedByTenantAndSource(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := context.Background()
	base := b.Sc.Alert("AL-1")
	otherTenant := base
	otherTenant.TenantID = "bank-other"
	a1, err := b.Adler.OpenOrAppend(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	a2, err := b.Adler.OpenOrAppend(ctx, otherTenant)
	if err != nil {
		t.Fatal(err)
	}
	if a1.CaseID == a2.CaseID {
		t.Fatal("different tenants shared a case")
	}
	before, err := b.Store.Get(ctx, base.TenantID, a1.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	otherSource := base
	otherSource.Source = "core"
	if _, err := b.Adler.OpenOrAppend(ctx, otherSource); err != nil {
		t.Fatal(err)
	}
	after, err := b.Store.Get(ctx, base.TenantID, a1.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Evidence) != len(before.Evidence)+1 {
		t.Fatalf("different source did not append evidence: %d -> %d", len(before.Evidence), len(after.Evidence))
	}
}

func TestOpenOrAppend_InvalidAlert(t *testing.T) {
	base := testkit.NewBiz(t).Sc.Alert("AL-1")
	cases := []model.Alert{base, base, base, base, base}
	cases[0].TenantID = ""
	cases[1].AlertID = ""
	cases[2].CaseKey = ""
	cases[3].Source = ""
	cases[4].Source = "not-a-source"
	for _, alert := range cases {
		b := testkit.NewBiz(t)
		if _, err := b.Adler.OpenOrAppend(context.Background(), alert); errs.Reason(err) != errs.ReasonInvalidAlert {
			t.Fatalf("err = %v, want INVALID_ALERT", err)
		}
		list, _, err := b.Store.List(context.Background(), alert.TenantID, "", 100, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 0 {
			t.Fatalf("stored %d cases", len(list))
		}
		ack, err := b.Adler.OpenOrAppend(context.Background(), b.Sc.Alert("AL-1"))
		if err != nil {
			t.Fatal(err)
		}
		if ack.CaseID != "case-1" {
			t.Fatalf("next case id = %s, want case-1", ack.CaseID)
		}
	}
}

func TestOpenOrAppend_EvidenceRedacted(t *testing.T) {
	b := testkit.NewBiz(t)
	ack, err := b.Adler.OpenOrAppend(context.Background(), b.Sc.Alert("AL-1"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := b.Store.Get(context.Background(), b.Sc.Tenant, ack.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	blob := strings.Join(values(c.Evidence[0].Summary), " ")
	if strings.Contains(blob, "h-hk-01") || strings.Contains(blob, "5000000") {
		t.Fatalf("summary leaked data: %#v", c.Evidence[0].Summary)
	}
}

func TestOpenOrAppend_ProjectionRetryAfterFailure(t *testing.T) {
	b := testkit.NewBiz(t, testkit.WithFailingProjector(1))
	ctx := context.Background()
	alert := b.Sc.Alert("AL-1")
	ack, err := b.Adler.OpenOrAppend(ctx, alert)
	if err == nil {
		t.Fatal("first projection should fail")
	}
	if _, err := b.Store.Get(ctx, alert.TenantID, ack.CaseID); err != nil {
		t.Fatalf("case missing after commit: %v", err)
	}
	if _, err := b.Adler.OpenOrAppend(ctx, alert); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := b.Store.EdgeByTxn(ctx, alert.TenantID, "t1"); err != nil || !ok {
		t.Fatalf("t1 edge ok=%v err=%v", ok, err)
	}
}

func TestCaseRepo_VersionConflict(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := context.Background()
	c := &model.Case{ID: "case-x", TenantID: "t", CaseKey: "k", State: model.StateNew}
	if err := b.Store.Save(ctx, c, 0); err != nil {
		t.Fatal(err)
	}
	if c.Version != 1 {
		t.Fatalf("version = %d", c.Version)
	}
	again := &model.Case{ID: "case-x", TenantID: "t", CaseKey: "k", State: model.StateNew, Version: 1}
	if err := b.Store.Save(ctx, again, 0); errs.Reason(err) != errs.ReasonCaseVersionConflict {
		t.Fatalf("err = %v", err)
	}
	got, err := b.Store.Get(ctx, "t", "case-x")
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 {
		t.Fatalf("version changed to %d", got.Version)
	}
}

func TestTx_RollbackUndoesWrites(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := context.Background()
	ch, cancel := b.Store.Hub().Subscribe("t", "c-x")
	defer cancel()
	err := b.Store.InTx(ctx, func(ctx context.Context) error {
		c := &model.Case{ID: "c-x", TenantID: "t", CaseKey: "k", State: model.StateNew}
		if err := b.Store.Save(ctx, c, 0); err != nil {
			return err
		}
		ev := &model.Event{TenantID: "t", CaseID: "c-x", Type: "case.created", At: time.Now().UTC(), Payload: map[string]any{"case_key": "k"}}
		if err := b.Store.Append(ctx, ev); err != nil {
			return err
		}
		return errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if _, err := b.Store.Get(ctx, "t", "c-x"); errs.Reason(err) != errs.ReasonCaseNotFound {
		t.Fatalf("get err = %v", err)
	}
	select {
	case ev := <-ch:
		t.Fatalf("hub received %+v", ev)
	default:
	}
}

func hasTypes(evs []model.Event, want ...string) bool {
	got := map[string]bool{}
	for _, ev := range evs {
		got[ev.Type] = true
	}
	for _, typ := range want {
		if !got[typ] {
			return false
		}
	}
	return true
}

func typesOf(evs []model.Event) []string {
	out := make([]string, len(evs))
	for i, ev := range evs {
		out[i] = ev.Type
	}
	return out
}

func values(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
