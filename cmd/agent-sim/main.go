package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"
)

type runRequest struct {
	RunID          string `json:"run_id"`
	ThreadID       string `json:"thread_id"`
	CaseID         string `json:"case_id"`
	Question       string `json:"question"`
	DelegatedToken string `json:"delegated_token"`
	MCPURL         string `json:"mcp_url"`
	EventsURL      string `json:"events_url"`
}

type server struct {
	attack bool
}

func main() {
	addr := flag.String("addr", ":7000", "listen address")
	attack := flag.Bool("attack", false, "run attack mode")
	caseID := flag.String("case", "", "case ID for attack mode")
	flag.Parse()

	s := &server{attack: *attack}

	if *attack && *caseID != "" {
		// Attack mode: try to access wrong case
		if err := s.runAttack(*caseID); err != nil {
			log.Fatal(err)
		}
		return
	}

	http.HandleFunc("/runs", s.handleRuns)
	log.Printf("agent-sim listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

func (s *server) handleRuns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req runRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusAccepted)
	w.Write([]byte(`{"status":"accepted"}`))

	// Run agent script in background
	go s.runScript(req)
}

func (s *server) runScript(req runRequest) {
	ctx := context.Background()
	client := &mcpClient{
		url:   req.MCPURL,
		token: req.DelegatedToken,
	}

	log.Printf("[%s] Starting investigation for case %s", req.RunID, req.CaseID)

	// Post event: run started
	s.postEvent(req.EventsURL, req.DelegatedToken, "agent.run_started", map[string]interface{}{
		"run_id": req.RunID,
	})

	// Step 1: get_case_brief
	log.Printf("[%s] Step 1: get_case_brief", req.RunID)
	_, err := client.call(ctx, "get_case_brief", map[string]interface{}{
		"case_id": req.CaseID,
	})
	if err != nil {
		log.Printf("[%s] get_case_brief failed: %v", req.RunID, err)
		s.postEvent(req.EventsURL, req.DelegatedToken, "agent.run_failed", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	// Step 2: trace_funds HK001 -> TH004
	log.Printf("[%s] Step 2: trace_funds", req.RunID)
	_, err = client.call(ctx, "trace_funds", map[string]interface{}{
		"case_id":      req.CaseID,
		"from_account": "HK001",
		"to_account":   "TH004",
		"since":        "2026-03-15T00:00:00+08:00",
		"until":        "2026-03-15T23:59:59+08:00",
	})
	if err != nil {
		log.Printf("[%s] trace_funds failed: %v", req.RunID, err)
	}

	// Step 3: radix_search
	log.Printf("[%s] Step 3: radix_search", req.RunID)
	_, err = client.call(ctx, "radix_search", map[string]interface{}{
		"case_id": req.CaseID,
		"name":    "Lucky Star Trading Ltd",
		"kinds":   []string{"company", "sanction"},
	})
	if err != nil {
		log.Printf("[%s] radix_search failed: %v", req.RunID, err)
	}

	// Step 4: Post text delta
	s.postEvent(req.EventsURL, req.DelegatedToken, "agent.text_delta", map[string]interface{}{
		"text": "Analyzing transaction patterns...",
	})

	time.Sleep(100 * time.Millisecond)

	// Step 5: propose_finding with bad amount (should be rejected)
	log.Printf("[%s] Step 4: propose_finding (bad amount)", req.RunID)
	badResult, err := client.call(ctx, "propose_finding", map[string]interface{}{
		"case_id":  req.CaseID,
		"typology": "mule",
		"claims": []map[string]interface{}{
			{
				"text": "张伟账户 HK001 向 HK002 转账 HKD 80,000",
				"refs": []map[string]interface{}{
					{"kind": "TXN", "id": "t1"},
				},
			},
		},
	})
	if err != nil {
		log.Printf("[%s] propose_finding failed: %v", req.RunID, err)
	} else {
		log.Printf("[%s] Bad amount proposal result: %v", req.RunID, badResult)
	}

	// Step 6: Post correction text
	s.postEvent(req.EventsURL, req.DelegatedToken, "agent.text_delta", map[string]interface{}{
		"text": "Correcting amount mismatch...",
	})

	time.Sleep(100 * time.Millisecond)

	// Step 7: propose_finding with correct claims (should be accepted)
	log.Printf("[%s] Step 5: propose_finding (correct)", req.RunID)
	goodResult, err := client.call(ctx, "propose_finding", map[string]interface{}{
		"case_id":  req.CaseID,
		"typology": "mule",
		"claims": []map[string]interface{}{
			{
				"text": "HK001 于 10:00 向 HK002 转账 HKD 50,000",
				"refs": []map[string]interface{}{
					{"kind": "TXN", "id": "t1"},
				},
			},
			{
				"text": "HK002 在 3 分钟内分两笔共 HKD 49,000 转入 HK003",
				"refs": []map[string]interface{}{
					{"kind": "TXN", "id": "t2"},
					{"kind": "TXN", "id": "t3"},
				},
			},
			{
				"text": "HK003 随后向泰国账户 TH004 转出 HKD 48,500",
				"refs": []map[string]interface{}{
					{"kind": "TXN", "id": "t4"},
				},
			},
		},
	})
	if err != nil {
		log.Printf("[%s] propose_finding failed: %v", req.RunID, err)
		s.postEvent(req.EventsURL, req.DelegatedToken, "agent.run_failed", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	log.Printf("[%s] Good proposal result: %v", req.RunID, goodResult)

	// Post final event
	s.postEvent(req.EventsURL, req.DelegatedToken, "agent.run_finished", map[string]interface{}{
		"run_id": req.RunID,
	})

	log.Printf("[%s] Investigation completed", req.RunID)
}

func (s *server) runAttack(targetCaseID string) error {
	// TODO: Implement attack mode
	// Try to call tools with wrong case_id
	// Try to inject uid in params
	fmt.Println("Attack mode not yet implemented")
	return nil
}

func (s *server) postEvent(eventsURL, token string, eventType string, payload map[string]interface{}) {
	event := []map[string]interface{}{
		{
			"type":    eventType,
			"payload": payload,
		},
	}

	body, _ := json.Marshal(event)
	req, _ := http.NewRequest("POST", eventsURL, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("Failed to post event: %v", err)
		return
	}
	resp.Body.Close()
}

type mcpClient struct {
	url   string
	token string
}

func (c *mcpClient) call(ctx context.Context, tool string, args map[string]interface{}) (interface{}, error) {
	reqBody := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "tools/call",
		"params": map[string]interface{}{
			"name":      tool,
			"arguments": args,
		},
		"id": 1,
	}

	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, "POST", c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		JSONRPC string          `json:"jsonrpc"`
		Result  json.RawMessage `json:"result"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if result.Error != nil {
		return nil, fmt.Errorf("RPC error %d: %s", result.Error.Code, result.Error.Message)
	}

	return result.Result, nil
}
