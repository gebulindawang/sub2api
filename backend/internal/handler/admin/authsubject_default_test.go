//go:build !unit && !integration

package admin

import "github.com/Wei-Shaw/sub2api/internal/testutil/authsubjecttest"

func init() {
	authsubjecttest.Configure()
}
