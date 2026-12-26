// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux || darwin

package sandboxstep

import (
	"context"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dagucloud/dagu/v2/internal/agentcli"
	"github.com/dagucloud/dagu/v2/internal/sandbox/clicache"
	"github.com/dagucloud/dagu/v2/internal/sandbox/owner"
)

// A step holds each build of an agent CLI that it takes, so that Dagu
// deletes none of them until it ends and releases them.
func TestHeldCLIs(t *testing.T) {
	host := owner.Host{Dir: t.TempDir()}
	claude, ok := agentcli.Lookup("claude")
	require.True(t, ok)
	release := claude.Sandbox.Release
	build, ok := release.Build(goruntime.GOARCH, agentcli.LibcMusl)
	require.True(t, ok)
	// The build is in place, as a download leaves it in the folder of the
	// builds of the host, so that none is downloaded.
	clis := filepath.Join(host.Dir, "clis")
	require.NoError(t, os.MkdirAll(filepath.Join(clis, build.SHA256), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(clis, build.SHA256, "claude"), nil, 0o755)) //nolint:gosec // a program of the test

	step := &Sandbox{host: host, log: io.Discard}
	program, err := step.addCLI(context.Background(), "claude", release, agentcli.LibcMusl)
	require.NoError(t, err)
	require.Equal(t, []string{filepath.Dir(program)}, step.tools)

	remove := func() bool {
		t.Helper()
		stored, err := clicache.List(clis)
		require.NoError(t, err)
		require.Len(t, stored, 1)
		gone, err := clicache.Remove(clis, stored[0])
		require.NoError(t, err)
		return gone
	}
	require.False(t, remove())
	require.NoError(t, releaseCLIs(step.clis))
	require.True(t, remove())
}
