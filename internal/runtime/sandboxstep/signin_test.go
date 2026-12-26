// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package sandboxstep

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dagucloud/dagu/v2/internal/agentcli"
	"github.com/dagucloud/dagu/v2/internal/namespace"
	"github.com/dagucloud/dagu/v2/internal/sandbox/owner"
)

// A command of a CLI without a key gets the folder of the sign-in of the CLI
// for the namespace of the step, which Dagu makes for the user of Dagu
// alone. A key, also of a model connection, or a folder of the CLI that the
// step names itself wins, and an empty variable names none.
func TestSignIn(t *testing.T) {
	host := owner.Host{Dir: t.TempDir()}
	box := &Sandbox{host: host, namespace: owner.Namespace{Name: namespace.DefaultName}}
	claude := lookUpCLI(t, "claude")

	env, share, err := box.SignIn(claude, []string{"PATH=/bin", "ANTHROPIC_API_KEY="})
	require.NoError(t, err)
	dir := filepath.Join(host.Dir, "signins", "default", "claude")
	assert.Equal(t, []string{"PATH=/bin", "ANTHROPIC_API_KEY=", "CLAUDE_CONFIG_DIR=" + dir}, env)
	assert.Equal(t, &owner.Share{Path: dir}, share)
	info, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	for _, set := range []string{"ANTHROPIC_API_KEY=sk-test", "CLAUDE_CONFIG_DIR=/work/.claude"} {
		env, share, err := box.SignIn(claude, []string{"PATH=/bin", set})
		require.NoError(t, err)
		assert.Equal(t, []string{"PATH=/bin", set}, env)
		assert.Nil(t, share)
	}

	env, share, err = box.SignIn(lookUpCLI(t, "goose"), []string{"PATH=/bin"})
	require.NoError(t, err)
	assert.Equal(t, []string{"PATH=/bin"}, env)
	assert.Nil(t, share)
}

// The command that signs a CLI in names the namespace of the step while
// namespaces are on, by its ID on the host of a worker that does not know
// it.
func TestNotSignedIn(t *testing.T) {
	for _, tc := range []struct {
		name       string
		namespaces bool
		ns         owner.Namespace
		want       string
	}{
		{"NamespacesOff", false, owner.Namespace{Name: namespace.DefaultName}, "dagu sandbox sign-in claude"},
		{"Default", true, owner.Namespace{Name: namespace.DefaultName}, "dagu sandbox sign-in claude"},
		{"Named", true, owner.Namespace{ID: "0b3a8e0e-6f0b-4c47-9d64-1f1f7c1a2b3c", Name: "ops"}, "dagu sandbox sign-in --namespace ops claude"},
		{"Remote", true, owner.Namespace{ID: "0b3a8e0e-6f0b-4c47-9d64-1f1f7c1a2b3c", Name: "ops", Remote: true},
			"dagu sandbox sign-in --namespace 0b3a8e0e-6f0b-4c47-9d64-1f1f7c1a2b3c claude"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := &Sandbox{host: owner.Host{Namespaces: tc.namespaces}, namespace: tc.ns}
			assert.Equal(t, tc.want, box.NotSignedIn("claude"))
		})
	}
}

func lookUpCLI(t *testing.T, name string) *agentcli.CLI {
	t.Helper()
	cli, ok := agentcli.Lookup(name)
	require.True(t, ok)
	return cli
}
