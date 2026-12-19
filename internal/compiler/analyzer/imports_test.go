package analyzer

import (
	"testing"

	src "github.com/nevalang/neva/pkg/ast"
	"github.com/stretchr/testify/require"
)

// Explicit std:builtin imports must be rejected, even under an alias;
// other imports are untouched.
func TestValidateFileImports(t *testing.T) {
	tests := []struct {
		imports map[string]src.Import
		name    string
		wantErr bool
	}{
		{name: "no imports"},
		{
			name:    "other std package",
			imports: map[string]src.Import{"fmt": {Module: "std", Package: "fmt"}},
		},
		{
			name:    "explicit builtin",
			imports: map[string]src.Import{"builtin": {Module: "std", Package: "builtin"}},
			wantErr: true,
		},
		{
			name:    "aliased builtin",
			imports: map[string]src.Import{"b": {Module: "std", Package: "builtin"}},
			wantErr: true,
		},
		{
			name:    "user module package named builtin",
			imports: map[string]src.Import{"builtin": {Module: "mylib", Package: "builtin"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFileImports(tt.imports)
			if !tt.wantErr {
				require.Nil(t, err)
				return
			}
			require.NotNil(t, err)
			require.Equal(t, "package `builtin` is imported explicitly", err.Message)
			require.Equal(t, builtinImportNote, err.Note)
			require.Equal(t, []string{"remove `builtin` from the imports"}, err.Help)
		})
	}
}
