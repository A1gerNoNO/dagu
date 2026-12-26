// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package agentcli

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/dagucloud/dagu/v2/internal/ir"
)

func TestOwnSignIns(t *testing.T) {
	t.Parallel()
	harness := func(config map[string]any) ir.Step {
		return ir.Step{ExecutorConfig: ir.ExecutorConfig{Type: "harness", Config: config}}
	}
	names := func(clis []*CLI) []string {
		var out []string
		for _, cli := range clis {
			out = append(out, cli.Name)
		}
		return out
	}
	custom := ir.HarnessDefinitions{"claude": {Binary: "my-claude"}}
	llm := &ir.LLMConfig{Connection: "anthropic", Model: "sonnet"}

	for _, tc := range []struct {
		name    string
		step    ir.Step
		defs    ir.HarnessDefinitions
		inherit bool
		want    []string
	}{
		{name: "OwnSignIn", step: harness(map[string]any{"provider": "claude"}), want: []string{"claude"}},
		{name: "Connection", step: harness(map[string]any{"provider": "claude", "connection": "anthropic", "model": "sonnet"})},
		{name: "InheritedConnection", step: harness(map[string]any{"provider": "claude"}), inherit: true},
		{name: "SettingsOption", step: harness(map[string]any{"provider": "claude", "settings": "/etc/claude.json"})},
		{name: "ProfileArg", step: harness(map[string]any{"provider": "codex", "args": []string{"--profile", "local"}})},
		{name: "Reference", step: harness(map[string]any{"provider": "${AGENT}"})},
		{name: "NoSignIn", step: harness(map[string]any{"provider": "amp"})},
		{name: "CustomHarness", step: harness(map[string]any{"provider": "claude"}), defs: custom},
		{name: "Command", step: ir.Step{ExecutorConfig: ir.ExecutorConfig{Type: "command"}}},
		{
			// A fallback that runs once the first attempt fails counts too,
			// and a CLI counts once.
			name: "Fallbacks",
			step: harness(map[string]any{"provider": "codex", "fallback": []any{
				map[string]any{"provider": "claude", "connection": "anthropic", "model": "sonnet"},
				map[string]any{"provider": "claude"},
				map[string]any{"provider": "codex"},
			}}),
			want: []string{"codex", "claude"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, names(OwnSignIns(tc.step, tc.defs, llm, tc.inherit)))
		})
	}
}

func TestOwns(t *testing.T) {
	t.Parallel()
	claude, _ := Lookup("claude")
	codex, _ := Lookup("codex")
	for _, key := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "claude_code_use_bedrock", "CLAUDE_CONFIG_DIR"} {
		assert.True(t, claude.Model.Owns(key), key)
	}
	for _, key := range []string{"CLAUDE_CODE_ENABLE_TELEMETRY", "OPENAI_API_KEY", "HOME"} {
		assert.False(t, claude.Model.Owns(key), key)
	}
	for _, key := range []string{"OPENAI_API_KEY", "CODEX_API_KEY", "codex_home"} {
		assert.True(t, codex.Model.Owns(key), key)
	}
	assert.False(t, codex.Model.Owns("ANTHROPIC_API_KEY"))
}
