package memory

import "github.com/leixiaoxiao7/221b-go/internal/biz/model"

func cloneCase(c *model.Case) *model.Case {
	if c == nil {
		return nil
	}
	out := *c
	out.Evidence = cloneEvidence(c.Evidence)
	if c.Finding != nil {
		f := *c.Finding
		f.Claims = append([]model.Claim(nil), c.Finding.Claims...)
		out.Finding = &f
	}
	return &out
}

func cloneEvidence(in []model.Evidence) []model.Evidence {
	if in == nil {
		return nil
	}
	out := make([]model.Evidence, len(in))
	for i, ev := range in {
		out[i] = ev
		out[i].Summary = cloneStringMap(ev.Summary)
	}
	return out
}

func cloneNode(n model.Node) model.Node {
	n.Attrs = cloneStringMap(n.Attrs)
	return n
}

func cloneEdge(e model.Edge) model.Edge {
	e.Attrs = cloneStringMap(e.Attrs)
	return e
}

func cloneEvent(ev model.Event) model.Event {
	ev.Payload = cloneAnyMap(ev.Payload)
	if ev.PrevHash != nil {
		ev.PrevHash = append([]byte(nil), ev.PrevHash...)
	}
	if ev.Hash != nil {
		ev.Hash = append([]byte(nil), ev.Hash...)
	}
	return ev
}

func cloneStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneAnyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
