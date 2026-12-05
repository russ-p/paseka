package runtime

import (
	"testing"

	"github.com/russ-p/paseka/internal/colony"
)

// TestConditionInheritEnvPassesPiAdapterCredential pins that inherit_env: bee
// forwards the credential a Pi adapter names with api_key_env, not just the
// fixed Cursor and Claude variables.
func TestConditionInheritEnvPassesPiAdapterCredential(t *testing.T) {
	t.Setenv("PI_ADAPTER_KEY", "pi-secret")
	t.Setenv("ANTHROPIC_API_KEY", "claude-secret")

	tests := []struct {
		name      string
		adapter   string
		ctx       colony.Context
		inherit   string
		wantName  string
		wantValue string
	}{
		{
			name:      "pi api_key_env",
			adapter:   "pi",
			ctx:       colony.Context{Pi: colony.PiAdapterConfig{APIKeyEnv: "PI_ADAPTER_KEY"}},
			wantName:  "PI_ADAPTER_KEY",
			wantValue: "pi-secret",
		},
		{
			name:    "pi without api_key_env",
			adapter: "pi",
		},
		{
			name:    "opencode has no credential mechanism",
			adapter: "opencode",
		},
		{
			name:      "claude fixed variable",
			adapter:   "claude",
			ctx:       colony.Context{Claude: colony.ClaudeAdapterConfig{APIKeyEnv: "ANTHROPIC_API_KEY"}},
			wantName:  "ANTHROPIC_API_KEY",
			wantValue: "claude-secret",
		},
		{
			name:    "none inherits nothing",
			adapter: "pi",
			ctx:     colony.Context{Pi: colony.PiAdapterConfig{APIKeyEnv: "PI_ADAPTER_KEY"}},
			inherit: colony.ConditionInheritEnvNone,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inherit := tc.inherit
			if inherit == "" {
				inherit = colony.ConditionInheritEnvBee
			}
			reaction := colony.DirectReaction{Condition: &colony.Condition{InheritEnv: inherit}}
			bee := colony.Bee{Role: "presenter", Adapter: tc.adapter}
			r := &Reactor{}
			env := conditionHostEnv(r.conditionDeclaredEnv(reaction, bee, &trailExecutionContext{Colony: tc.ctx}))

			if tc.wantName == "" {
				for _, name := range []string{"PI_ADAPTER_KEY", "CURSOR_API_KEY", "ANTHROPIC_API_KEY"} {
					if value, ok := env[name]; ok {
						t.Fatalf("inherited %s=%q, want no credential", name, value)
					}
				}
				return
			}
			if got := env[tc.wantName]; got != tc.wantValue {
				t.Fatalf("%s = %q, want %q", tc.wantName, got, tc.wantValue)
			}
		})
	}
}
