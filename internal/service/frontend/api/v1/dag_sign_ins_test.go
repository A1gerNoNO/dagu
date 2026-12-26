// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package api_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dagucloud/dagu/v2/api/v1"
	"github.com/dagucloud/dagu/v2/internal/sandbox/owner"
	"github.com/dagucloud/dagu/v2/internal/service/frontend"
	"github.com/dagucloud/dagu/v2/internal/test"
)

// agentDAG is a DAG whose steps run in its sandbox, with head before its
// steps, and the step review, whose attempt is with.
func agentDAG(head, with string) string {
	return head + "steps:\n  - id: review\n    action: harness.run\n    with: { prompt: Review., " + with + " }\n"
}

// signInsOf returns whether the details of the DAG of file tell that it may
// lack a sign-in, and the sign-ins that its run lacks.
func signInsOf(t *testing.T, server test.Server, file string) (bool, api.DAGSignIns) {
	t.Helper()
	var details api.GetDAGDetails200JSONResponse
	server.Client().Get("/api/v1/dags/"+file).ExpectStatus(http.StatusOK).Send(t).Unmarshal(t, &details)
	var signIns api.DAGSignIns
	server.Client().Get("/api/v1/dags/"+file+"/sign-ins").ExpectStatus(http.StatusOK).Send(t).Unmarshal(t, &signIns)
	return details.SandboxSignIns, signIns
}

// A run on the host of the server names each agent CLI of its sandboxed
// steps that no connection, variable, or sign-in serves, once, with the
// first step that runs it.
func TestDAGSignIns(t *testing.T) {
	t.Parallel()
	host := newFakeSandboxHost()
	server := test.SetupServer(t, test.WithServerOptions(frontend.WithSandboxHost(host)))
	hostName, err := os.Hostname()
	require.NoError(t, err)
	dir := server.Config.Paths.DAGsDir
	writeDAG(t, dir, "agents.yaml", `sandbox: true
steps:
  - id: review
    action: harness.run
    with: { provider: claude, prompt: Review. }
  - id: again
    action: harness.run
    with: { provider: claude, prompt: Again. }
  - id: fix
    action: harness.run
    with: { provider: codex, prompt: Fix. }
  - id: test
    run: make test
`)

	needs, signIns := signInsOf(t, server, "agents")
	assert.True(t, needs)
	assert.Equal(t, api.DAGSignIns{Host: hostName, Missing: []api.MissingSignIn{
		{Cli: "claude", Step: "review"},
		{Cli: "codex", Step: "fix"},
	}}, signIns)

	host.mu.Lock()
	host.signedIn = map[string][]string{"default": {"claude"}}
	host.mu.Unlock()
	_, signIns = signInsOf(t, server, "agents")
	assert.Equal(t, []api.MissingSignIn{{Cli: "codex", Step: "fix"}}, signIns.Missing)
}

// Each variable that gives the CLI a key or other settings, from any source
// of the run, and a model connection, serve it without a sign-in. So does
// a named sandbox in which a person opened a shell, and Dagu says nothing
// of a sandbox of another image, whose variables and files it does not read.
func TestDAGSignIns_Served(t *testing.T) {
	t.Parallel()
	host := newFakeSandboxHost(
		owner.Info{Namespace: owner.Namespace{Name: "default"}, Name: "shell", Kept: true},
		owner.Info{Namespace: owner.Namespace{Name: "default"}, Name: "steps"},
	)
	server := test.SetupServer(t, test.WithServerOptions(frontend.WithSandboxHost(host)))
	dir := server.Config.Paths.DAGsDir
	require.NoError(t, os.WriteFile(filepath.Join(dir, "claude.env"), []byte("ANTHROPIC_API_KEY=from-a-file\n"), 0o600))

	for _, tc := range []struct {
		file, head, with string
		// static tells that the definition alone shows that the run needs
		// no sign-in, so that the details say so too.
		static bool
	}{
		{file: "env", head: "sandbox: true\nenv:\n  - ANTHROPIC_API_KEY: a-key\n", with: "provider: claude", static: true},
		{file: "params", head: "sandbox: true\nparams:\n  - ANTHROPIC_API_KEY: \"\"\n", with: "provider: claude", static: true},
		{file: "secret", head: "sandbox: true\nsecrets:\n  - name: CLAUDE_CODE_OAUTH_TOKEN\n    provider: env\n    key: TOKEN\n", with: "provider: claude", static: true},
		{file: "dotenv", head: "sandbox: true\ndotenv: claude.env\n", with: "provider: claude"},
		{file: "connection", head: "sandbox: true\n", with: "provider: claude, connection: anthropic, model: sonnet", static: true},
		{file: "image", head: "sandbox: { image: alpine:3.22 }\n", with: "provider: claude", static: true},
		{file: "kept", head: "sandbox: { name: shell }\n", with: "provider: claude"},
	} {
		writeDAG(t, dir, tc.file+".yaml", agentDAG(tc.head, tc.with))
		needs, signIns := signInsOf(t, server, tc.file)
		assert.Equal(t, !tc.static, needs, tc.file)
		assert.Empty(t, signIns.Missing, tc.file)
	}

	// A step that sets a variable of the CLI serves only itself.
	writeDAG(t, dir, "steps.yaml", `sandbox: { name: steps }
steps:
  - id: keyed
    env:
      - CODEX_API_KEY: a-key
    action: harness.run
    with: { provider: codex, prompt: Review. }
  - id: fix
    action: harness.run
    with: { provider: codex, prompt: Fix. }
`)
	_, signIns := signInsOf(t, server, "steps")
	assert.Equal(t, []api.MissingSignIn{{Cli: "codex", Step: "fix"}}, signIns.Missing)

	// The default profile of the DAG gives its variables to a run that
	// names no profile, and the global defaults to every run.
	writeDAG(t, dir, "profiled.yaml", agentDAG("sandbox: true\n", "provider: claude"))
	server.Client().Post("/api/v1/profiles", api.CreateRuntimeProfileJSONRequestBody{Name: "prod"}).
		ExpectStatus(http.StatusCreated).Send(t)
	server.Client().Put("/api/v1/profiles/prod/variables/ANTHROPIC_API_KEY", api.SetRuntimeProfileVariableRequest{Value: "a-key"}).
		ExpectStatus(http.StatusOK).Send(t)
	prod := api.RuntimeProfileName("prod")
	server.Client().Put("/api/v1/dags/profiled/settings", api.UpdateDAGSettingsJSONRequestBody{Profile: &prod}).
		ExpectStatus(http.StatusOK).Send(t)
	_, signIns = signInsOf(t, server, "profiled")
	assert.Empty(t, signIns.Missing)

	writeDAG(t, dir, "global.yaml", agentDAG("sandbox: true\n", "provider: codex"))
	_, signIns = signInsOf(t, server, "global")
	assert.Equal(t, []api.MissingSignIn{{Cli: "codex", Step: "review"}}, signIns.Missing)
	server.Client().Put("/api/v1/profiles/_global/variables/OPENAI_API_KEY", api.SetRuntimeProfileVariableRequest{Value: "a-key"}).
		ExpectStatus(http.StatusOK).Send(t)
	_, signIns = signInsOf(t, server, "global")
	assert.Empty(t, signIns.Missing)
}

// A run that goes to a worker, which can be one of several hosts and reads
// its own .env files, and one that a person binds to a node at its start
// lack no sign-in that Dagu can tell.
func TestDAGSignIns_OtherHosts(t *testing.T) {
	t.Parallel()
	server := test.SetupServer(t, test.WithCoordinatorEnabled(), test.WithServerOptions(frontend.WithSandboxHost(newFakeSandboxHost())))
	dir := server.Config.Paths.DAGsDir
	writeDAG(t, dir, "local.yaml", agentDAG("sandbox: true\n", "provider: claude"))
	writeDAG(t, dir, "worker.yaml", agentDAG("sandbox: true\nworker_selector:\n  gpu: \"true\"\n", "provider: claude"))
	writeDAG(t, dir, "node.yaml", agentDAG("sandbox: true\nnode: required\n", "provider: claude"))

	needs, signIns := signInsOf(t, server, "local")
	assert.True(t, needs)
	assert.Len(t, signIns.Missing, 1)
	for _, file := range []string{"worker", "node"} {
		needs, signIns := signInsOf(t, server, file)
		assert.False(t, needs, file)
		assert.Empty(t, signIns.Missing, file)
	}
}
