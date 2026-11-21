package testkit

import (
	"fmt"
	"sync"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// FixedClock always returns the same instant.
type FixedClock time.Time

// Now implements model.Clock.
func (c FixedClock) Now() time.Time { return time.Time(c) }

// SeqIDGen returns prefix-1, prefix-2, ...
type SeqIDGen struct {
	mu sync.Mutex
	n  map[string]int
}

// NewSeqIDGen returns an empty generator.
func NewSeqIDGen() *SeqIDGen { return &SeqIDGen{n: map[string]int{}} }

// New implements model.IDGen.
func (g *SeqIDGen) New(prefix string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n[prefix]++
	return fmt.Sprintf("%s-%d", prefix, g.n[prefix])
}

var _ model.Clock = FixedClock{}
var _ model.IDGen = (*SeqIDGen)(nil)
