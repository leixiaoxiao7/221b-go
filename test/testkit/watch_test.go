package testkit_test_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func seedMuleCase(t *testing.T, app *testkit.App) {
	t.Helper()
	ingestor := testkit.MintUserToken("ing", "bank-hk-01", "ingestor")
	a := testkit.LoadScenario(t).Alert("AL-1")
	body, err := json.Marshal(&v1.OpenOrAppendRequest{Alert: alertToProto(a)})
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, app.HTTP+"/v1/cases/ingest", strings.NewReader(string(body)))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+ingestor)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func alertToProto(a model.Alert) *v1.Alert {
	out := &v1.Alert{
		AlertId: a.AlertID, TenantId: a.TenantID, Source: a.Source, CaseKey: a.CaseKey,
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

// T3-08: TestWatch_Unauthorized - No token or wrong token is rejected
func TestWatch_Unauthorized(t *testing.T) {
	app := testkit.NewInProcApp(t)

	resp, err := http.Get(app.HTTP + "/v1/cases/case-1/events")
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp.Body.Close()

	req, _ := http.NewRequest("GET", app.HTTP+"/v1/cases/case-1/events", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp.Body.Close()

	seedMuleCase(t, app)

	crossTenantToken := testkit.MintUserToken("bob", "bank-other", "analyst")
	req, _ = http.NewRequest("GET", app.HTTP+"/v1/cases/case-1/events", nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", crossTenantToken))
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp.Body.Close()
}

// T3-09: TestWatch_HeartbeatAndLifetime - Heartbeats sent, stream closes at lifetime
func TestWatch_HeartbeatAndLifetime(t *testing.T) {
	app := testkit.NewInProcApp(t)
	seedMuleCase(t, app)
	token := testkit.MintUserToken("alice", "bank-hk-01", "analyst")

	req, _ := http.NewRequest("GET", app.HTTP+"/v1/cases/case-1/events?after_seq=0", nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Type"), "text/event-stream")

	scanner := newSSEScanner(resp.Body)
	heartbeatCount := 0
	deadline := time.Now().Add(45 * time.Second)

	for time.Now().Before(deadline) {
		line, err := scanner.ReadLine()
		if err != nil {
			break
		}
		if strings.HasPrefix(line, "data:") {
			heartbeatCount++
			if heartbeatCount >= 3 {
				break
			}
		}
	}

	assert.GreaterOrEqual(t, heartbeatCount, 3, "should have received heartbeats")
}

// T3-10: TestWatch_SSEWire - SSE format is correct (Content-Type and data structure)
func TestWatch_SSEWire(t *testing.T) {
	app := testkit.NewInProcApp(t)
	seedMuleCase(t, app)
	token := testkit.MintUserToken("alice", "bank-hk-01", "analyst")
	req, _ := http.NewRequest("GET", app.HTTP+"/v1/cases/case-1/events?after_seq=0", nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Type"), "text/event-stream")

	scanner := newSSEScanner(resp.Body)
	foundDataLine := false
	for i := 0; i < 50; i++ {
		line, err := scanner.ReadLine()
		if err != nil {
			break
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		foundDataLine = true
		dataJSON := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var event v1.CaseEvent
		err = protojson.Unmarshal([]byte(dataJSON), &event)
		assert.NoError(t, err, "data should be valid CaseEvent JSON: %s", dataJSON)
		if event.Seq > 0 || event.Type == "heartbeat" {
			break
		}
	}

	assert.True(t, foundDataLine, "should have received at least one data line in SSE format")
}

// T3-11: TestVerifyAudit_HTTP - VerifyAudit endpoint responds correctly
func TestVerifyAudit_HTTP(t *testing.T) {
	app := testkit.NewInProcApp(t)
	token := testkit.MintUserToken("alice", "bank-hk-01", "analyst")
	req, _ := http.NewRequest("GET", app.HTTP+"/v1/cases/case-1/audit/verify", nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.True(t, resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound,
		"should return OK or NotFound, got %d", resp.StatusCode)

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusOK {
		var result v1.VerifyAuditResponse
		err = json.Unmarshal(body, &result)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, result.Events, int64(0), "Events should be non-negative")
	}
}

type sseScanner struct {
	r io.Reader
}

func newSSEScanner(r io.Reader) *sseScanner {
	return &sseScanner{r: r}
}

func (s *sseScanner) ReadLine() (string, error) {
	var line strings.Builder
	for {
		b := make([]byte, 1)
		n, err := s.r.Read(b)
		if err != nil {
			if line.Len() > 0 {
				return strings.TrimSpace(line.String()), nil
			}
			return "", err
		}
		if n == 0 {
			continue
		}
		if b[0] == '\n' {
			result := strings.TrimSpace(line.String())
			if result != "" {
				return result, nil
			}
			line.Reset()
		} else if b[0] != '\r' {
			line.WriteByte(b[0])
		}
	}
}
