package testkit_test_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"

	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestHTTP_ErrorMapping(t *testing.T) {
	app := testkit.NewInProcApp(t)
	token := testkit.MintUserToken("alice", "bank-hk-01", "analyst")
	resp := testkit.DoHTTP(t, app, http.MethodGet, "/v1/cases/case-404", token, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body := decodeErr(t, resp)
	if body.Reason != "CASE_NOT_FOUND" {
		t.Fatalf("body = %+v", body)
	}
	if strings.Contains(body.Message, "pq:") || strings.Contains(body.Message, "connection refused") {
		t.Fatalf("message leaked internals: %s", body.Message)
	}
}

func TestGRPC_SameImplementation(t *testing.T) {
	app := testkit.NewInProcApp(t)
	ingestor := testkit.MintUserToken("ing", "bank-hk-01", "ingestor")
	analyst := testkit.MintUserToken("alice", "bank-hk-01", "analyst")
	alert := testkit.LoadScenario(t).Alert("AL-1")
	testkit.DoHTTP(t, app, http.MethodPost, "/v1/cases/ingest", ingestor, mustJSON(t, &v1.OpenOrAppendRequest{Alert: alertProto(alert)})).Body.Close()
	httpResp := testkit.DoHTTP(t, app, http.MethodGet, "/v1/cases/case-1", analyst, nil)
	defer httpResp.Body.Close()
	if httpResp.StatusCode != http.StatusOK {
		t.Fatalf("http status %d", httpResp.StatusCode)
	}
	raw, _ := io.ReadAll(httpResp.Body)
	var viaHTTP v1.Case
	if err := json.Unmarshal(raw, &viaHTTP); err != nil {
		t.Fatalf("body %s: %v", raw, err)
	}
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+analyst))
	viaGRPC, err := app.Client.GetCase(ctx, &v1.GetCaseRequest{CaseId: "case-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(&viaHTTP, viaGRPC) {
		t.Fatalf("http %+v grpc %+v", &viaHTTP, viaGRPC)
	}
}

func TestHTTP_Unauthenticated(t *testing.T) {
	app := testkit.NewInProcApp(t)
	health := testkit.DoHTTP(t, app, http.MethodGet, "/healthz", "", nil)
	health.Body.Close()
	if health.StatusCode != http.StatusOK {
		t.Fatalf("healthz = %d", health.StatusCode)
	}
	for _, token := range []string{"", "not-a-jwt", badSig(), expired()} {
		resp := testkit.DoHTTP(t, app, http.MethodGet, "/v1/cases/case-1", token, nil)
		body := decodeErr(t, resp)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized || body.Reason != "UNAUTHENTICATED" {
			t.Fatalf("token %q status %d body %+v", token, resp.StatusCode, body)
		}
	}
}

func TestAuthz_CrossTenant(t *testing.T) {
	app := testkit.NewInProcApp(t)
	ingestor := testkit.MintUserToken("ing", "bank-hk-01", "ingestor")
	alert := testkit.LoadScenario(t).Alert("AL-1")
	testkit.DoHTTP(t, app, http.MethodPost, "/v1/cases/ingest", ingestor, mustJSON(t, &v1.OpenOrAppendRequest{Alert: alertProto(alert)})).Body.Close()
	other := testkit.MintUserToken("bob", "bank-other", "analyst")
	resp := testkit.DoHTTP(t, app, http.MethodGet, "/v1/cases/case-1", other, nil)
	defer resp.Body.Close()
	body := decodeErr(t, resp)
	if resp.StatusCode != http.StatusForbidden || body.Reason != "FORBIDDEN_CASE" {
		t.Fatalf("status %d body %+v", resp.StatusCode, body)
	}
}

func TestAuthz_RoleRequired(t *testing.T) {
	app := testkit.NewInProcApp(t)
	analyst := testkit.MintUserToken("alice", "bank-hk-01", "analyst")
	alert := testkit.LoadScenario(t).Alert("AL-1")
	resp := testkit.DoHTTP(t, app, http.MethodPost, "/v1/cases/ingest", analyst, mustJSON(t, &v1.OpenOrAppendRequest{Alert: alertProto(alert)}))
	defer resp.Body.Close()
	body := decodeErr(t, resp)
	if resp.StatusCode != http.StatusForbidden || body.Reason != "ROLE_REQUIRED" {
		t.Fatalf("status %d body %+v", resp.StatusCode, body)
	}
}

type errBody struct {
	Code    int    `json:"code"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func do(t *testing.T, app *testkit.App, method, path, token string, body []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, app.HTTP+path, strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func decodeErr(t *testing.T, resp *http.Response) errBody {
	t.Helper()
	var body errBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

func mustJSON(t *testing.T, msg any) []byte {
	t.Helper()
	b, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func badSig() string {
	token, err := authn.Issue("wrong-secret", testkit.TestAudience, principal.Principal{Sub: "a", Tenant: "bank-hk-01", Roles: []string{"analyst"}}, time.Now().Add(time.Hour))
	if err != nil {
		panic(err)
	}
	return token
}

func expired() string {
	token, err := authn.Issue(testkit.TestSecret, testkit.TestAudience, principal.Principal{Sub: "a", Tenant: "bank-hk-01", Roles: []string{"analyst"}}, time.Now().Add(-time.Hour))
	if err != nil {
		panic(err)
	}
	return token
}

func alertProto(a model.Alert) *v1.Alert {
	out := &v1.Alert{
		AlertId:    a.AlertID,
		TenantId:   a.TenantID,
		Source:     a.Source,
		CaseKey:    a.CaseKey,
		OccurredAt: timestamppb.New(a.OccurredAt),
	}
	for _, sub := range a.Subjects {
		ps := &v1.Subject{IdNoHash: sub.IDNoHash, Accounts: sub.Accounts}
		for _, n := range sub.Names {
			ps.Names = append(ps.Names, &v1.Name{Text: n.Text, Lang: n.Lang})
		}
		out.Subjects = append(out.Subjects, ps)
	}
	for _, txn := range a.Txns {
		out.Txns = append(out.Txns, &v1.Txn{
			TxnId: txn.TxnID, FromAccount: txn.From, ToAccount: txn.To,
			AmountMinor: txn.AmountMinor, Currency: txn.Currency, BookedAt: timestamppb.New(txn.BookedAt),
		})
	}
	return out
}
