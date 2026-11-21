package conf

import (
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
)

// Load reads configuration from path and from process environment.
// Placeholders such as ${B221_DEV_JWT_SECRET:default} resolve against env keys
// because env.NewSource with no prefix inserts each variable under its full name.
func Load(path string) (*Bootstrap, func(), error) {
	c := config.New(
		config.WithSource(
			file.NewSource(path),
			env.NewSource(),
		),
	)
	if err := c.Load(); err != nil {
		_ = c.Close()
		return nil, nil, err
	}
	var bc Bootstrap
	if err := c.Scan(&bc); err != nil {
		_ = c.Close()
		return nil, nil, err
	}
	return &bc, func() { _ = c.Close() }, nil
}
