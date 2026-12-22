//go:build unix

package runtime

import (
	"os"
	"os/signal"
	"syscall"
)

func subscribeSIGQUIT() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGQUIT)
	return ch, func() {
		signal.Stop(ch)
	}
}
