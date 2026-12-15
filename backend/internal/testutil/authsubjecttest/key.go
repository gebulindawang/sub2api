// Package authsubjecttest provides an installation key for untagged test binaries.
// The unit and integration builds already receive a key from authsubject.
package authsubjecttest

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/authsubject"
)

// Configure is called only from package-level test setup. Each go test binary
// has its own copy of authsubject's state, separate from authsubject's own tests.
func Configure() {
	if err := authsubject.ConfigureInstallationKey(strings.Repeat("01", 32)); err != nil {
		panic(err)
	}
}
