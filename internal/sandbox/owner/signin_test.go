// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux || darwin

package owner_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dagucloud/dagu/v2/internal/sandbox/owner"
)

// A CLI has a sign-in for a namespace while its folder holds each file of
// the sign-in as a regular file; a link, which a program of a sandbox can
// make, counts as none. Each namespace has its own. Sign-out deletes the
// folder, and the deletion of a namespace deletes all of its folders.
func TestSignIns(t *testing.T) {
	ctx := context.Background()
	host := owner.Host{Dir: t.TempDir()}
	ops := owner.Namespace{ID: "0b3a8e0e-6f0b-4c47-9d64-1f1f7c1a2b3c", Name: "ops"}
	signedIn := func(ns owner.Namespace) map[string]bool {
		t.Helper()
		list, err := owner.SignIns(host, ns)
		require.NoError(t, err)
		got := map[string]bool{}
		for _, in := range list {
			got[in.CLI] = in.SignedIn
		}
		return got
	}
	assert.Equal(t, map[string]bool{"claude": false, "codex": false, "gemini": false}, signedIn(defaultNamespace))

	claude, err := owner.SignInDir(host, defaultNamespace, "claude")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(claude, ".claude.json"), []byte("{}"), 0o600))
	assert.False(t, signedIn(defaultNamespace)["claude"], "a folder without the credentials")
	require.NoError(t, os.Symlink("/etc/hosts", filepath.Join(claude, ".credentials.json")))
	assert.False(t, signedIn(defaultNamespace)["claude"], "a link to the credentials")
	require.NoError(t, os.Remove(filepath.Join(claude, ".credentials.json")))
	require.NoError(t, os.WriteFile(filepath.Join(claude, ".credentials.json"), []byte("{}"), 0o600))
	gemini, err := owner.SignInDir(host, defaultNamespace, "gemini")
	require.NoError(t, err)
	require.NoError(t, os.Symlink("/etc", filepath.Join(gemini, ".gemini")))
	assert.Equal(t, map[string]bool{"claude": true, "codex": false, "gemini": false}, signedIn(defaultNamespace))
	assert.False(t, signedIn(ops)["claude"], "another namespace")

	require.ErrorIs(t, owner.SignOut(ctx, host, defaultNamespace, "codex"), owner.ErrNotFound)
	require.NoError(t, owner.SignOut(ctx, host, defaultNamespace, "claude"))
	assert.NoDirExists(t, claude)
	require.ErrorIs(t, owner.SignOut(ctx, host, defaultNamespace, "gemini"), owner.ErrNotFound)
	assert.NoDirExists(t, gemini, "sign-out deletes a folder without a sign-in too")
	_, err = owner.SignInDir(host, defaultNamespace, "goose")
	require.ErrorIs(t, err, owner.ErrNoSignIn)

	codex, err := owner.SignInDir(host, ops, "codex")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(codex, "auth.json"), []byte("{}"), 0o600))
	assert.True(t, signedIn(ops)["codex"])
	require.NoError(t, owner.DeleteSignIns(ctx, host, ops))
	assert.NoDirExists(t, filepath.Join(host.Dir, "signins", ops.ID))
	require.NoError(t, owner.DeleteSignIns(ctx, host, ops), "a namespace without sign-ins")
}
