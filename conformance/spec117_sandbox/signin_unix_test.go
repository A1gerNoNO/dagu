// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux || darwin

package spec117_sandbox_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// signInStub is a CLI of the provider claude that writes its sign-in, and
// the folder of it, for the prompt SIGN_IN, and tells whether it has one.
const signInStub = `#!/bin/sh
if [ "$(cat)" = SIGN_IN ]; then
	echo '{}' > "$CLAUDE_CONFIG_DIR/.credentials.json"
	echo "$CLAUDE_CONFIG_DIR" > sign-in-dir
fi
if [ -f "$CLAUDE_CONFIG_DIR/.credentials.json" ]; then echo "signed in"; else echo "no sign-in"; fi
`

// Once a CLI wrote its sign-in, agent steps without a key use it in a named
// sandbox and in one of their run, and dagu sandbox sign-in lists it. A step
// with the key, a run step, and a shell do not see it. A sign-out deletes
// its folder. A CLI of which Dagu knows no build signs in only from an image
// that has it, and the sandbox of the sign-in does not stay.
func TestSandboxSignIn(t *testing.T) {
	t.Parallel()

	h := newSandboxHost(t)
	h.dagu.WriteExecutable("stubs/claude", signInStub)

	steps := h.run(t, 0, "run_sign_in.yaml", "STUBS="+h.dagu.ProjectPath("stubs"))
	for _, name := range []string{"write", "named", "unnamed"} {
		require.Equal(t, "succeeded", steps[name].Status, "%s: %s", name, steps[name].Error)
		require.Contains(t, steps[name].Stdout, "signed in\n", name)
	}
	require.Contains(t, steps["keyed"].Stdout, "no sign-in\n", steps["keyed"].Error)
	require.Equal(t, "none\n", steps["command"].Stdout, steps["command"].Error)

	list := h.dagu.RunWithEnv(h.env, "sandbox", "sign-in")
	list.ExpectExitCode(0)
	list.ExpectStdout("CLI     SIGNED IN\nclaude  yes\ncodex   no\ngemini  no\n")
	data, err := os.ReadFile(h.dagu.ProjectPath("sign-in-dir"))
	require.NoError(t, err)
	dir := strings.TrimSpace(string(data))
	h.dagu.RunWithEnv(h.env, "sandbox", "shell", "sign-in", "--", "test", "-e", dir).ExpectExitCode(1)

	signOut := h.dagu.RunWithEnv(h.env, "sandbox", "sign-out", "claude")
	signOut.ExpectExitCode(0)
	signOut.ExpectStdout("Signed claude out.\n")
	require.NoDirExists(t, dir)

	gemini := h.dagu.RunWithEnv(h.env, "sandbox", "sign-in", "--image", alpine, "gemini")
	gemini.ExpectExitCode(1)
	gemini.ExpectStderrContains("the image " + alpine + " has no gemini, and Dagu knows no Linux build of it that it could add; sign it in with an image that has it")
	h.requireNoRunSandbox(t)
}

// requireNoRunSandbox waits until the host of h holds no sandbox of a run,
// such as that of a sign-in, which Dagu deletes once its CLI ended.
func (h sandboxHost) requireNoRunSandbox(t *testing.T) {
	t.Helper()
	runs := filepath.Join(strings.TrimPrefix(h.env[0], "DAGU_HOME="), "data", "sandboxes", "runs")
	require.Eventually(t, func() bool {
		left, err := os.ReadDir(runs)
		return err == nil && len(left) == 0
	}, ownerWait, 100*time.Millisecond, "a sandbox of a run is left on the host")
}
