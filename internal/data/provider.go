package data

import (
	"github.com/google/wire"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
)

// ProviderSet is the Wire provider set for the data layer.
var ProviderSet = wire.NewSet(
	NewData,
	NewRedisClient,
	ProvideRadixSource,
)

// ProvideRadixSource provides the Radix external source.
func ProvideRadixSource() radix.Source {
	return LoadRadixFixture()
}
