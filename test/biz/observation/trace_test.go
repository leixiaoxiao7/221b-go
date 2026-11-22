package observation_test_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

func TestProject_TxnEdgeIdempotent(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	if _, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-2")); err != nil {
		t.Fatal(err)
	}
	edge, ok, err := b.Store.EdgeByTxn(ctx, b.Sc.Tenant, "t1")
	if err != nil || !ok {
		t.Fatalf("edge ok=%v err=%v", ok, err)
	}
	created, err := b.Store.UpsertEdge(ctx, b.Sc.Tenant, edge)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("second t1 projection created a new edge")
	}
}

func TestProject_OwnsEdges(t *testing.T) {
	b := ingestAll(t)
	want := []string{
		model.OwnsEdgeID(model.SubjectIDNode("h-hk-01"), model.AccountNodeID("HK001")),
		model.OwnsEdgeID(model.SubjectIDNode("h-hk-02"), model.AccountNodeID("HK002")),
		model.OwnsEdgeID(model.SubjectIDNode("br-5566"), model.AccountNodeID("HK003")),
		model.OwnsEdgeID(model.SubjectIDNode("h-th-77"), model.AccountNodeID("TH004")),
	}
	for _, id := range want {
		if !edgeExists(t, b, id) {
			t.Fatalf("missing owns edge %s", id)
		}
	}
	if n := countKind(t, b, "owns"); n != 4 {
		t.Fatalf("owns edges = %d, want 4", n)
	}
}

func TestProject_SameNameCandidateNotMerged(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	if _, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-3")); err != nil {
		t.Fatal(err)
	}
	idNode := model.SubjectIDNode("h-hk-01")
	nameNode := model.SubjectNameNode("ZHANG WEI")
	if _, ok, _ := b.Store.GetNode(ctx, b.Sc.Tenant, idNode); !ok {
		t.Fatal("id subject missing")
	}
	if _, ok, _ := b.Store.GetNode(ctx, b.Sc.Tenant, nameNode); !ok {
		t.Fatal("name subject missing")
	}
	edges, err := b.Store.Edges(ctx, b.Sc.Tenant, nameNode)
	if err != nil {
		t.Fatal(err)
	}
	var cand *model.Edge
	for i := range edges {
		if edges[i].Kind == "same_name_candidate" {
			cand = &edges[i]
			break
		}
	}
	if cand == nil || cand.Attrs["rule"] != "latin_exact" {
		t.Fatalf("candidate = %+v", cand)
	}
	ends := cand.From + " " + cand.To
	if !strings.Contains(ends, idNode) || !strings.Contains(ends, nameNode) {
		t.Fatalf("candidate ends = %s", ends)
	}
}

func TestProject_LinkSuggestedAcrossCases(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	if _, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-0")); err != nil {
		t.Fatal(err)
	}
	ack, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-2"))
	if err != nil {
		t.Fatal(err)
	}
	evs, err := b.Store.ListAll(ctx, b.Sc.Tenant, ack.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, ev := range evs {
		if ev.Type != "link.suggested" {
			continue
		}
		if ev.Payload["other_case_id"] == "case-1" && ev.Payload["via_node"] == model.AccountNodeID("TH004") {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %+v", evs)
	}
}

func TestProject_GraphPatchedOnlyWhenNew(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	ack, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-1"))
	if err != nil {
		t.Fatal(err)
	}
	n := countEvent(t, b, ack.CaseID, "graph.patched")
	if _, err := b.Adler.OpenOrAppend(ctx, b.Sc.Alert("AL-1")); err != nil {
		t.Fatal(err)
	}
	if got := countEvent(t, b, ack.CaseID, "graph.patched"); got != n {
		t.Fatalf("graph.patched %d -> %d", n, got)
	}
}

func TestTrace_MonotonicTime(t *testing.T) {
	b := ingestAll(t)
	since, until := march15()
	res := trace(t, b, observationQuery(b, "HK001", "TH004", since, until, 0, "", 0, 0))
	if res.Truncated {
		t.Fatal("truncated")
	}
	got := txnJoin(res.Paths)
	want := []string{"t1,t2,t4", "t1,t3,t4"}
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Fatalf("paths = %v", got)
	}
	for _, p := range got {
		if strings.Contains(p, "t5") {
			t.Fatalf("path contains t5: %s", p)
		}
	}
}

func TestTrace_OpenEnded(t *testing.T) {
	b := ingestAll(t)
	since, until := march15()
	q := observationQuery(b, "HK001", "", since, until, 0, "", 3, 0)
	res := trace(t, b, q)
	got := txnJoin(res.Paths)
	want := []string{"t1", "t1,t2", "t1,t3", "t1,t2,t4", "t1,t3,t4"}
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Fatalf("paths = %v", got)
	}
}

func TestTrace_PathsCarryTxnIDs(t *testing.T) {
	b := ingestAll(t)
	since, until := march15()
	res := trace(t, b, observationQuery(b, "HK001", "TH004", since, until, 0, "", 0, 0))
	for _, p := range res.Paths {
		if len(p.TxnIDs) != len(p.NodeIDs)-1 {
			t.Fatalf("path %+v", p)
		}
		for i, txn := range p.TxnIDs {
			if p.EdgeIDs[i] != "txn:"+txn {
				t.Fatalf("edge %s txn %s", p.EdgeIDs[i], txn)
			}
		}
	}
}

func TestTrace_HardLimitRejected(t *testing.T) {
	b := ingestAll(t)
	since, _ := march15()
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	cases := []observation.TraceQuery{
		{MaxHops: 7},
		{MaxPaths: 21},
		{Since: since, Until: since.Add(32 * 24 * time.Hour)},
	}
	for _, extra := range cases {
		q := observationQuery(b, "HK001", "TH004", since, since.Add(24*time.Hour), 0, "", 0, 0)
		if extra.MaxHops != 0 {
			q.MaxHops = extra.MaxHops
		}
		if extra.MaxPaths != 0 {
			q.MaxPaths = extra.MaxPaths
		}
		if !extra.Until.IsZero() {
			q.Since, q.Until = extra.Since, extra.Until
		}
		if _, err := b.Obs.Trace(ctx, q); errs.Reason(err) != errs.ReasonQueryBudgetExceeded {
			t.Fatalf("query %+v err = %v", q, err)
		}
	}
}

func TestTrace_DefaultsApplied(t *testing.T) {
	b := ingestAll(t)
	since, until := march15()
	res := trace(t, b, observationQuery(b, "HK001", "TH004", since, until, 0, "", 0, 0))
	if len(res.Paths) != 2 {
		t.Fatalf("paths = %d", len(res.Paths))
	}
}

func TestTrace_Truncated(t *testing.T) {
	b := ingestAll(t)
	since, until := march15()
	res := trace(t, b, observationQuery(b, "HK001", "", since, until, 0, "", 3, 2))
	if len(res.Paths) != 2 || !res.Truncated {
		t.Fatalf("paths=%d truncated=%v", len(res.Paths), res.Truncated)
	}
}

func TestTrace_ExpandBudget(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := testkit.AnalystContext("t")
	c := &model.Case{ID: "case-fan", TenantID: "t", CaseKey: "fan", State: model.StateNew}
	if err := b.Store.Save(ctx, c, 0); err != nil {
		t.Fatal(err)
	}
	root := "A"
	if err := b.Store.UpsertNode(ctx, "t", model.Node{ID: model.AccountNodeID(root), Kind: "account", Label: root}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Store.AddCaseMember(ctx, "t", c.ID, model.AccountNodeID(root)); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)
	n := 0
	for i := 0; i < 100; i++ {
		mid := fmt.Sprintf("M%d", i)
		addAcct(t, b, c.ID, mid)
		link(t, b, root, mid, fmt.Sprintf("e%d", n), when)
		n++
		for j := 0; j < 100; j++ {
			leaf := fmt.Sprintf("L%d_%d", i, j)
			addAcct(t, b, c.ID, leaf)
			link(t, b, mid, leaf, fmt.Sprintf("e%d", n), when.Add(time.Minute))
			n++
		}
	}
	start := time.Now()
	res, err := b.Obs.Trace(ctx, observation.TraceQuery{CaseID: c.ID, FromAccount: root, MaxHops: 2, MaxPaths: 10})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatalf("trace took %s", time.Since(start))
	}
	if !res.Truncated {
		t.Fatal("want truncated")
	}
}

func TestTrace_NoCycle(t *testing.T) {
	b := testkit.NewBiz(t)
	ctx := testkit.AnalystContext("t")
	c := &model.Case{ID: "case-cyc", TenantID: "t", CaseKey: "cyc", State: model.StateNew}
	if err := b.Store.Save(ctx, c, 0); err != nil {
		t.Fatal(err)
	}
	addAcct(t, b, c.ID, "A")
	addAcct(t, b, c.ID, "B")
	when := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)
	link(t, b, "A", "B", "ab", when)
	link(t, b, "B", "A", "ba", when.Add(time.Minute))
	res, err := b.Obs.Trace(ctx, observation.TraceQuery{CaseID: c.ID, FromAccount: "A", MaxHops: 4})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Paths {
		seen := map[string]bool{}
		for _, id := range p.NodeIDs {
			if seen[id] {
				t.Fatalf("cycle in %+v", p.NodeIDs)
			}
			seen[id] = true
		}
	}
}

func TestTrace_MinAmountAndCurrency(t *testing.T) {
	b := ingestAll(t)
	since, until := march15()
	res := trace(t, b, observationQuery(b, "HK001", "TH004", since, until, 2450000, "", 0, 0))
	got := txnJoin(res.Paths)
	if len(got) != 1 || got[0] != "t1,t3,t4" {
		t.Fatalf("paths = %v", got)
	}
	none := trace(t, b, observationQuery(b, "HK001", "TH004", since, until, 0, "USD", 0, 0))
	if len(none.Paths) != 0 {
		t.Fatalf("usd paths = %v", txnJoin(none.Paths))
	}
}

func TestTrace_TenantIsolation(t *testing.T) {
	b := ingestAll(t)
	since, until := march15()
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	ack, _ := b.Store.FindOpenByKey(ctx, b.Sc.Tenant, "HK001")
	other := testkit.AnalystContext("bank-other")
	if _, err := b.Obs.Trace(other, observation.TraceQuery{CaseID: ack.ID, FromAccount: "HK001", Since: since, Until: until}); errs.Reason(err) != errs.ReasonForbiddenCase {
		t.Fatalf("err = %v", err)
	}
	when := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)
	_ = b.Store.UpsertNode(ctx, "bank-other", model.Node{ID: model.AccountNodeID("HK001"), Kind: "account"})
	_ = b.Store.UpsertNode(ctx, "bank-other", model.Node{ID: model.AccountNodeID("ZZ"), Kind: "account"})
	_, _ = b.Store.UpsertEdge(ctx, "bank-other", model.Edge{
		ID: "txn:t-other", Kind: "transacted", From: model.AccountNodeID("HK001"), To: model.AccountNodeID("ZZ"),
		TxnID: "t-other", AmountMinor: 1, Currency: "HKD", BookedAt: when,
	})
	res := trace(t, b, observationQuery(b, "HK001", "", since, until, 0, "", 3, 0))
	for _, p := range res.Paths {
		for _, txn := range p.TxnIDs {
			if txn == "t-other" {
				t.Fatal("foreign edge leaked")
			}
		}
	}
}

func TestTrace_FromNotCaseMember(t *testing.T) {
	b := ingestAll(t)
	since, until := march15()
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	ack, _ := b.Store.FindOpenByKey(ctx, b.Sc.Tenant, "HK001")
	_, err := b.Obs.Trace(ctx, observation.TraceQuery{CaseID: ack.ID, FromAccount: "HK999", Since: since, Until: until})
	if errs.Reason(err) != errs.ReasonForbiddenCase {
		t.Fatalf("err = %v", err)
	}
}

func TestGetGraph_NeighborhoodCapped(t *testing.T) {
	b := ingestAll(t)
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	ack, err := b.Store.FindOpenByKey(ctx, b.Sc.Tenant, "HK001")
	if err != nil || ack == nil {
		t.Fatal(err)
	}
	if _, err := b.Obs.GetGraph(ctx, ack.ID, "", 4); errs.Reason(err) != errs.ReasonQueryBudgetExceeded {
		t.Fatalf("err = %v", err)
	}
	c := &model.Case{ID: "case-wide", TenantID: "t", CaseKey: "wide", State: model.StateNew}
	if err := b.Store.Save(ctx, c, 0); err != nil {
		t.Fatal(err)
	}
	center := "acct:hub"
	addAcct(t, b, c.ID, "hub")
	when := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 399; i++ {
		leaf := fmt.Sprintf("n%d", i)
		addAcct(t, b, c.ID, leaf)
		link(t, b, "hub", leaf, fmt.Sprintf("w%d", i), when)
	}
	g, err := b.Obs.GetGraph(testkit.AnalystContext("t"), c.ID, center, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) != observation.HardMaxNodes && len(g.Nodes) > 300 {
		t.Fatalf("nodes = %d", len(g.Nodes))
	}
	if len(g.Nodes) > 300 || !g.Truncated {
		t.Fatalf("nodes=%d truncated=%v", len(g.Nodes), g.Truncated)
	}
}

func ingestAll(t *testing.T) *testkit.Biz {
	t.Helper()
	b := testkit.NewBiz(t)
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	for _, alert := range b.Sc.All() {
		if _, err := b.Adler.OpenOrAppend(ctx, alert); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func observationQuery(b *testkit.Biz, from, to string, since, until time.Time, min int64, currency string, hops, paths int) observation.TraceQuery {
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	ack, err := b.Store.FindOpenByKey(ctx, b.Sc.Tenant, "HK001")
	if err != nil || ack == nil {
		panic("missing HK001 case")
	}
	return observation.TraceQuery{
		CaseID: ack.ID, FromAccount: from, ToAccount: to,
		Since: since, Until: until, MinAmount: min, Currency: currency,
		MaxHops: hops, MaxPaths: paths,
	}
}

func trace(t *testing.T, b *testkit.Biz, q observation.TraceQuery) observation.TraceResult {
	t.Helper()
	res, err := b.Obs.Trace(testkit.AnalystContext(b.Sc.Tenant), q)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func txnJoin(paths []model.Path) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = strings.Join(p.TxnIDs, ",")
	}
	return out
}

func march15() (time.Time, time.Time) {
	loc := time.FixedZone("CST", 8*3600)
	since := time.Date(2026, 3, 15, 0, 0, 0, 0, loc)
	return since, since.Add(24 * time.Hour)
}

func edgeExists(t *testing.T, b *testkit.Biz, id string) bool {
	t.Helper()
	// Owns edges are discovered from either endpoint. Scan a few known nodes.
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	nodes := []string{
		model.SubjectIDNode("h-hk-01"), model.SubjectIDNode("h-hk-02"),
		model.SubjectIDNode("br-5566"), model.SubjectIDNode("h-th-77"),
		model.AccountNodeID("HK001"), model.AccountNodeID("HK002"),
		model.AccountNodeID("HK003"), model.AccountNodeID("TH004"),
	}
	for _, node := range nodes {
		edges, err := b.Store.Edges(ctx, b.Sc.Tenant, node)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range edges {
			if e.ID == id {
				return true
			}
		}
	}
	return false
}

func countKind(t *testing.T, b *testkit.Biz, kind string) int {
	t.Helper()
	ctx := testkit.AnalystContext(b.Sc.Tenant)
	seen := map[string]struct{}{}
	for _, alert := range b.Sc.All() {
		for _, sub := range alert.Subjects {
			id, ok := model.SubjectNodeID(sub)
			if !ok {
				continue
			}
			edges, _ := b.Store.Edges(ctx, b.Sc.Tenant, id)
			for _, e := range edges {
				if e.Kind == kind {
					seen[e.ID] = struct{}{}
				}
			}
		}
	}
	return len(seen)
}

func countEvent(t *testing.T, b *testkit.Biz, caseID, typ string) int {
	t.Helper()
	evs, err := b.Store.ListAll(testkit.AnalystContext(b.Sc.Tenant), b.Sc.Tenant, caseID)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range evs {
		if ev.Type == typ {
			n++
		}
	}
	return n
}

func addAcct(t *testing.T, b *testkit.Biz, caseID, acct string) {
	t.Helper()
	ctx := testkit.AnalystContext("t")
	id := model.AccountNodeID(acct)
	if err := b.Store.UpsertNode(ctx, "t", model.Node{ID: id, Kind: "account", Label: acct}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Store.AddCaseMember(ctx, "t", caseID, id); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, b *testkit.Biz, from, to, txn string, when time.Time) {
	t.Helper()
	_, err := b.Store.UpsertEdge(testkit.AnalystContext("t"), "t", model.Edge{
		ID: model.TxnEdgeID(txn), Kind: "transacted",
		From: model.AccountNodeID(from), To: model.AccountNodeID(to),
		TxnID: txn, AmountMinor: 1, Currency: "HKD", BookedAt: when,
	})
	if err != nil {
		t.Fatal(err)
	}
}
