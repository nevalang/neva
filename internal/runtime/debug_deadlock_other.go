//go:build !unix

package runtime

import "os"

func subscribeSIGQUIT() (<-chan os.Signal, func()) {
	return nil, func() {}
}
