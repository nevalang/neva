package test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	t.Cleanup(func() {
		for _, name := range []string{
			"with_open_create_test.txt",
			"with_open_create_err_test.txt",
		} {
			err := os.Remove(name)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("remove %s: %v", name, err)
			}
		}
	})

	out, _ := e2e.Run(t, []string{"run", "main"})
	require.Equal(
		t,
		"create_ok\nhello\nopen_ok\nmissing_err\nopen_handler_err\nhello\nhandler_err_preserved\nclose_err_only\nopen_handler_err\n",
		out,
	)
}
