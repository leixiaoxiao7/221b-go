package data

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
)

const unavailableName = "UNAVAILABLE_TRIGGER"

type fixtureFile struct {
	Radix []fixtureHit `json:"radix"`
}

type fixtureHit struct {
	HitID        string `json:"hit_id"`
	MatchNorm    string `json:"match_norm"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Date         string `json:"date"`
	Counterparty string `json:"counterparty"`
	Relation     string `json:"relation"`
	Source       string `json:"source"`
	SourceID     string `json:"source_id"`
}

// Fixture is the frozen radix slice of scenario_mule.json.
type Fixture struct {
	hits []fixtureHit
}

// LoadRadixFixture walks up from the working directory to find the scenario file.
// A missing file yields an empty fixture so a health check can still boot.
func LoadRadixFixture() *Fixture {
	dir, err := os.Getwd()
	if err != nil {
		return &Fixture{}
	}
	for {
		path := filepath.Join(dir, "testdata", "scenario_mule.json")
		if f, err := LoadFixture(path); err == nil {
			return f
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return &Fixture{}
		}
		dir = parent
	}
}

// LoadFixture reads radix hits from a scenario file.
func LoadFixture(path string) (*Fixture, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file fixtureFile
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, err
	}
	return &Fixture{hits: file.Radix}, nil
}

// Search matches normLatin(name) to match_norm and kind membership.
func (f *Fixture) Search(_ context.Context, q radix.SearchQuery) ([]radix.Hit, error) {
	if q.Name == unavailableName {
		return nil, errs.RadixUnavailable()
	}
	norm := model.NormLatin(q.Name)
	kinds := map[string]struct{}{}
	for _, kind := range q.Kinds {
		kinds[kind] = struct{}{}
	}
	var out []radix.Hit
	for _, hit := range f.hits {
		if hit.MatchNorm != norm {
			continue
		}
		if len(kinds) > 0 {
			if _, ok := kinds[hit.Kind]; !ok {
				continue
			}
		}
		out = append(out, toHit(hit))
	}
	return out, nil
}

// Get returns one hit by id.
func (f *Fixture) Get(_ context.Context, hitID string) (radix.Hit, bool, error) {
	for _, hit := range f.hits {
		if hit.HitID == hitID {
			return toHit(hit), true, nil
		}
	}
	return radix.Hit{}, false, nil
}

func toHit(hit fixtureHit) radix.Hit {
	return radix.Hit{
		HitID:        hit.HitID,
		Kind:         hit.Kind,
		Title:        hit.Title,
		Date:         hit.Date,
		Counterparty: hit.Counterparty,
		Relation:     hit.Relation,
		Source:       hit.Source,
		SourceID:     hit.SourceID,
	}
}
