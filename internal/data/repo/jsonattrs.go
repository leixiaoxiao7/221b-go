package repo

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// attrsFromJSON decodes a jsonb object into string attributes.
// Numeric and nested values are kept as their JSON text so a mixed object
// such as {"amount": 93228, "confidence": 1.0} still scans.
func attrsFromJSON(raw []byte) (map[string]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	if len(obj) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok {
			out[k] = s
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			continue
		}
		out[k] = string(b)
	}
	return out, nil
}

func applyEdgeAttrs(e *model.Edge, attrs map[string]string) {
	if e == nil {
		return
	}
	e.Attrs = attrs
	if v, ok := attrs["amount"]; ok {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			e.AmountMinor = n
		}
	}
	if v, ok := attrs["currency"]; ok {
		e.Currency = v
	}
	if v, ok := attrs["txn_id"]; ok {
		e.TxnID = v
	}
	if v, ok := attrs["booked_at"]; ok {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			e.BookedAt = t
		}
	}
}
