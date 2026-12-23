package mcp

import (
	"encoding/json"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/mcphandler"
)

func TestEncodeToolResultJSON(t *testing.T) {
	t.Parallel()

	out, err := encodeToolResultJSON(nil)
	if err != nil || out != "null" {
		t.Fatalf("nil result: got %q err=%v", out, err)
	}

	sample := &mcphandler.GetCaseBriefOutput{
		CaseID: "case-1",
		State:  "investigating",
	}
	text, err := encodeToolResultJSON(sample)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("not valid JSON: %v body=%s", err, text)
	}
	if decoded["case_id"] != "case-1" {
		t.Fatalf("case_id=%v", decoded["case_id"])
	}
}