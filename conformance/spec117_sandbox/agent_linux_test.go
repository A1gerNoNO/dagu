// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package spec117_sandbox_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/dagucloud/dagu/v2/conformance/harness"
)

const (
	// downloadLine starts the line of a step's log about the download of a
	// build of a CLI.
	downloadLine = "Dagu downloads "
	// buildsTimeout is the budget of a run that pulls node:26 and downloads
	// four builds of CLIs, about 1.3 GB in all.
	buildsTimeout = 8 * time.Minute
	// node is the image with glibc of the run with the builds of CLIs.
	node = "mirror.gcr.io/library/node:26"
	// adminPassword is the password of the administrator of the server
	// whose terminal these tests open.
	adminPassword = "adminpass"
	// claudeSignInLink starts the link that the sign-in of claude shows.
	claudeSignInLink = "https://claude.ai/oauth/authorize?"
)

// claudeStub is a CLI of the provider claude: it tells how it ran, or fails
// as a CLI without a sign-in, or waits, or reads the output of the repeat
// check that the prompt names and tries to change it, by the prompt.
const claudeStub = `#!/bin/sh
prompt=$(cat)
case "$prompt" in
SIGNED_OUT) echo "Not logged in · Please run /login"; exit 1 ;;
SLEEP) exec sleep 60 ;;
REPEAT*)
	check=$(printf '%s\n' "$prompt" | sed -n 's/^.*Last output: //p')
	if [ -n "$check" ]; then
		echo "check: $(cat "$check")"
		{ true >> "$check"; } 2>/dev/null || echo "the check is read-only"
	fi
	exit 0 ;;
esac
echo "args: $*"
echo "IS_SANDBOX=$IS_SANDBOX"
echo "prompt: $prompt"
[ -e /etc/alpine-release ] && echo "in the sandbox"
[ -e /tmp/codex-ran ] && echo "after codex"
exit 0
`

// codexStub is a CLI of the provider codex that fails, and leaves a mark in
// the files of the sandbox.
const codexStub = `#!/bin/sh
touch /tmp/codex-ran
echo "codex failed" >&2
exit 3
`

// A harness.run step runs the CLI of its provider in its sandbox, with
// IS_SANDBOX and the option with which the CLI works without asking, unless
// the step sets an option of its own about it. A fallback runs in the same
// sandbox. A CLI without a sign-in names the command that signs it in for
// the namespace on this host, and the variable of its key. A CLI
// that is not in the sandbox, with no build that Dagu knows, fails the step
// and is named. A timeout stops the CLI. The CLI reads the output of a
// failed repeat check, which it cannot change. A new working directory is
// made, also without excluded folders, which would make it.
func TestSandboxAgent(t *testing.T) {
	t.Parallel()

	h := newSandboxHost(t)
	h.dagu.WriteExecutable("stubs/claude", claudeStub)
	h.dagu.WriteExecutable("stubs/codex", codexStub)

	steps := h.run(t, 1, "run_agent.yaml", "STUBS="+h.dagu.ProjectPath("stubs"))

	agent := steps["agent"]
	require.Equal(t, "succeeded", agent.Status, agent.Error)
	require.Contains(t, agent.Stdout, "--dangerously-skip-permissions")
	require.Contains(t, agent.Stdout, "IS_SANDBOX=1\n")
	require.Contains(t, agent.Stdout, "prompt: Fix the tests.\n")
	require.Contains(t, agent.Stdout, "in the sandbox\n")

	fallback := steps["fallback"]
	require.Equal(t, "succeeded", fallback.Status, fallback.Error)
	require.Contains(t, fallback.Stderr, "codex failed")
	require.Contains(t, fallback.Stdout, "after codex\n")

	own := steps["own_option"]
	require.Equal(t, "succeeded", own.Status, own.Error)
	require.Contains(t, own.Stdout, "--permission-mode plan")
	require.NotContains(t, own.Stdout, "--dangerously-skip-permissions")

	signedOut := steps["signed_out"]
	require.Equal(t, "failed", signedOut.Status)
	require.Contains(t, signedOut.Error, `sign it in with "dagu sandbox sign-in claude", or give the step its API key in ANTHROPIC_API_KEY`)
	require.Contains(t, signedOut.Error, "ANTHROPIC_API_KEY")

	missing := steps["missing"]
	require.Equal(t, "failed", missing.Status)
	require.Contains(t, missing.Error, `the CLI "omp" is not in the sandbox, and Dagu knows no Linux build of it`)

	timeout := steps["timeout"]
	require.Equal(t, "failed", timeout.Status)
	require.Contains(t, timeout.Error, "timed out")

	repeat := steps["repeat"]
	require.Equal(t, "succeeded", repeat.Status, repeat.Error)
	require.Contains(t, repeat.Stdout, "check: check-said-no\n")
	require.Contains(t, repeat.Stdout, "the check is read-only\n")

	newDir := steps["new_dir"]
	require.Equal(t, "succeeded", newDir.Status, newDir.Error)
	require.Contains(t, newDir.Stdout, "/new/dir\n")
}

// Dagu adds the vendor's build of a CLI that a sandbox lacks, once for the
// host: the build for glibc to an image with glibc, the static builds of
// codex and goose, and the build for musl to an image with musl. Each
// starts. goose run takes no --version, so goose shows its help instead.
// The sign-in of claude, with dagu sandbox sign-in and in the terminal of
// the UI, then takes the build that fits its sandbox, downloads nothing, and
// shows the link of its page. Each ends with the person gone, and leaves no
// sandbox.
func TestSandboxAgentBuilds(t *testing.T) {
	t.Parallel()

	h := newSandboxHost(t)
	h.dagu = h.dagu.WithCommandTimeout(buildsTimeout)
	steps := h.run(t, 0, "run_agent_builds.yaml")

	for name, output := range map[string]string{
		"claude":       "2.1.353 (Claude Code)",
		"claude_again": "2.1.353 (Claude Code)",
		"claude_musl":  "2.1.353 (Claude Code)",
		"codex":        "codex-cli-exec 0.180.0",
		"goose":        "Usage: goose run",
	} {
		s := steps[name]
		require.Equal(t, "succeeded", s.Status, "%s: %s", name, s.Error)
		require.Contains(t, s.Stdout, output, name)
	}
	require.Contains(t, steps["claude"].Stderr, downloadLine+"claude 2.1.353")
	require.NotContains(t, steps["claude_again"].Stderr, downloadLine)
	require.Contains(t, steps["claude_musl"].Stderr, downloadLine+"claude 2.1.353")

	signIn := h.dagu.StartWithEnv(h.env, "sandbox", "sign-in", "--image", node, "claude")
	awaitStdout(t, signIn, claudeSignInLink)
	signIn.Stop()
	require.NotContains(t, signIn.Output(), downloadLine)
	h.requireNoRunSandbox(t)

	shown := h.terminalSignIn(t, "claude", node, claudeSignInLink)
	require.NotContains(t, shown, downloadLine)
	h.requireNoRunSandbox(t)
}

// A build of a CLI counts in sandbox.max_disk. To make room, Dagu deletes
// no build that a sign-in holds, and deletes it as an image that no sandbox
// needs once the sign-in ended.
func TestSandboxBuildSpace(t *testing.T) {
	t.Parallel()

	h := newSandboxHost(t)
	h.dagu = h.dagu.WithCommandTimeout(buildsTimeout)
	// full is the environment of a command for which the host is full:
	// Dagu deletes all that it may, and still makes no sandbox.
	full := append(slices.Clone(h.env), "DAGU_SANDBOX_MAX_DISK=1MiB")
	// version runs claude --version in a sandbox with musl, and returns
	// what its step wrote to stderr.
	version := func() string {
		t.Helper()
		claude := h.run(t, 0, "run_agent_version.yaml")["claude"]
		require.Contains(t, claude.Stdout, "2.1.353 (Claude Code)")
		return claude.Stderr
	}

	require.Contains(t, version(), downloadLine+"claude 2.1.353")
	held := h.dagu.StartWithEnv(h.env, "sandbox", "sign-in", "--image", alpine, "claude")
	awaitStdout(t, held, claudeSignInLink)
	other := h.dagu.RunWithEnv(full, "sandbox", "shell", "other", "--image", alpine, "--", "true")
	other.ExpectExitCode(1)
	other.ExpectStderrContains("sandbox.max_disk is 1.0 MiB")
	require.NotContains(t, version(), downloadLine)
	held.Stop()

	h.dagu.RunWithEnv(full, "sandbox", "shell", "other", "--image", alpine, "--", "true").ExpectExitCode(1)
	require.Contains(t, version(), downloadLine+"claude 2.1.353")
}

// terminalSignIn opens the terminal of the UI of a server of h for the
// sign-in of cli, in a sandbox of image, and returns what the terminal shows
// until it shows want. It then closes the terminal, as a person who leaves
// the page does.
func (h sandboxHost) terminalSignIn(t *testing.T, cli, image, want string) string {
	t.Helper()
	port := harness.FreePort(t)
	server := h.dagu.StartWithEnv(append(slices.Clone(h.env),
		"DAGU_AUTH_MODE=builtin",
		"DAGU_AUTH_BUILTIN_INITIAL_ADMIN_USERNAME=admin",
		"DAGU_AUTH_BUILTIN_INITIAL_ADMIN_PASSWORD="+adminPassword,
	), "server", "--host=127.0.0.1", "--port="+strconv.Itoa(port))
	defer server.Stop()
	api := fmt.Sprintf("127.0.0.1:%d/api/v1", port)
	ctx, cancel := context.WithTimeout(t.Context(), sandboxCommandTimeout)
	defer cancel()

	query := url.Values{"token": {login(ctx, t, server, "http://"+api)}, "signIn": {cli}, "image": {image}}
	conn, resp, err := websocket.Dial(ctx, "ws://"+api+"/terminal/ws?"+query.Encode(), nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	require.NoError(t, err)
	defer func() { _ = conn.CloseNow() }()
	var shown strings.Builder
	for !strings.Contains(shown.String(), want) {
		_, data, err := conn.Read(ctx)
		require.NoError(t, err, shown.String())
		var msg struct{ Type, Data string }
		require.NoError(t, json.Unmarshal(data, &msg))
		require.Equal(t, "output", msg.Type, msg.Data)
		text, err := base64.StdEncoding.DecodeString(msg.Data)
		require.NoError(t, err)
		shown.Write(text)
	}
	return shown.String()
}

// login returns a session token of the administrator of server, whose API
// is at api, once it answers.
func login(ctx context.Context, t *testing.T, server *harness.Process, api string) string {
	t.Helper()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, api+"/auth/login",
			strings.NewReader(`{"username":"admin","password":"`+adminPassword+`"}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			defer func() { _ = resp.Body.Close() }()
			require.Equal(t, http.StatusOK, resp.StatusCode)
			var answer struct{ Token string }
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&answer))
			return answer.Token
		}
		select {
		case <-server.Done():
			require.FailNow(t, "the server exited", server.FailureOutput())
		case <-ctx.Done():
			require.FailNow(t, "the server did not answer", "%v\n%s", err, server.Output())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
