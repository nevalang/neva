package test

import (
	"testing"

	"github.com/nevalang/neva/pkg/e2e"
	"github.com/stretchr/testify/require"
)

func Test(t *testing.T) {
	// Generic union literal payloads must be checked against resolved type args.
	_, stderr := e2e.Run(t, []string{"run", "main"}, e2e.WithCode(1))
	require.Contains(t, stderr, "main/main.neva:9:28: error: `'bad'` (`string`) can't be used as the value of tag `Some` (`int`)")
}
