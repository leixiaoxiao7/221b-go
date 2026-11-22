package repo

import (
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

func TestAttrsFromJSONMixedObject(t *testing.T) {
	raw := []byte(`{"amount":93228,"currency":"HKD","confidence":1.0,"name_variants":["客户004","Client-004"]}`)
	attrs, err := attrsFromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if attrs["currency"] != "HKD" {
		t.Fatalf("currency = %q", attrs["currency"])
	}
	if attrs["amount"] != "93228" {
		t.Fatalf("amount = %q", attrs["amount"])
	}
	if attrs["name_variants"] == "" {
		t.Fatal("name_variants dropped")
	}

	var edge model.Edge
	applyEdgeAttrs(&edge, attrs)
	if edge.AmountMinor != 93228 || edge.Currency != "HKD" {
		t.Fatalf("edge = %+v", edge)
	}
}

func TestApplyEdgeAttrsBookedAt(t *testing.T) {
	var edge model.Edge
	applyEdgeAttrs(&edge, map[string]string{
		"booked_at": "2026-11-21T05:15:20.630225Z",
	})
	if edge.BookedAt.IsZero() {
		t.Fatal("booked_at not parsed")
	}
	if edge.BookedAt.UTC().Format(time.RFC3339) != "2026-11-21T05:15:20Z" {
		t.Fatalf("booked_at = %s", edge.BookedAt)
	}
}
