package colony_test

import (
	"strings"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/protocol"
	"gopkg.in/yaml.v3"
)

func mustConditionCommand(t *testing.T, value string) colony.Command {
	t.Helper()
	var command colony.Command
	if err := yaml.Unmarshal([]byte(value), &command); err != nil {
		t.Fatal(err)
	}
	return command
}

func conditionBee(body string) string {
	return `role: presenter
adapter: cursor
prompt_template: presenter.md
worktree: true
subscribes:
  - type: MUTATION
    kind: code.proposal.isolated
    dispatch: direct
` + body
}

func TestLoadBeeConditionDefaults(t *testing.T) {
	root := t.TempDir()
	writeBeeYAML(t, root, "presenter", conditionBee(`    condition:
      command: ["sh", "$CONFIG_ROOT/.paseka/conditions/diff-large.sh"]
      on_error: run
`))

	bee, _, err := colony.LoadBee(root, "presenter")
	if err != nil {
		t.Fatal(err)
	}
	cond := bee.Subscribes[0].Condition
	if cond == nil {
		t.Fatal("condition was not loaded")
	}
	timeout, err := cond.TimeoutDuration()
	if err != nil {
		t.Fatal(err)
	}
	if timeout != colony.DefaultConditionTimeout {
		t.Fatalf("default timeout = %s, want %s", timeout, colony.DefaultConditionTimeout)
	}
	if got := cond.ResolvedWorkspace(); got != colony.ConditionWorkspaceColony {
		t.Fatalf("workspace = %q, want colony", got)
	}
	if got := cond.ResolvedInheritEnv(); got != colony.ConditionInheritEnvNone {
		t.Fatalf("inherit_env = %q, want none", got)
	}
}

func TestLoadBeeWithoutConditionUnchanged(t *testing.T) {
	root := t.TempDir()
	writeBeeYAML(t, root, "presenter", conditionBee(""))

	bee, _, err := colony.LoadBee(root, "presenter")
	if err != nil {
		t.Fatal(err)
	}
	if bee.Subscribes[0].Condition != nil {
		t.Fatal("absent condition loaded a block")
	}
	reactions := colony.DirectReactions(map[string]colony.Bee{"presenter": bee}, protocol.EventMutation, "code.proposal.isolated")
	if len(reactions) != 1 || reactions[0].Condition != nil {
		t.Fatalf("reactions = %+v", reactions)
	}
}

func TestLoadBeeRejectsInvalidConditions(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "bare string",
			body: `    condition: ./filter.sh
`,
			want: "must be a mapping",
		},
		{
			name: "unknown key",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
      on_error: run
      predicate: large
`,
			want: `unknown key "predicate"`,
		},
		{
			name: "missing command",
			body: `    condition:
      on_error: run
`,
			want: "condition.command is required",
		},
		{
			name: "empty command",
			body: `    condition:
      command: []
      on_error: run
`,
			want: "must not be empty",
		},
		{
			name: "invalid timeout",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
      timeout: soon
      on_error: run
`,
			want: "condition.timeout",
		},
		{
			name: "zero timeout",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
      timeout: 0s
      on_error: run
`,
			want: "positive duration",
		},
		{
			name: "timeout over maximum",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
      timeout: 3m
      on_error: run
`,
			want: "must not exceed",
		},
		{
			name: "missing on_error",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
`,
			want: "condition.on_error is required",
		},
		{
			name: "invalid on_error",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
      on_error: fail
`,
			want: "condition.on_error must be",
		},
		{
			name: "invalid workspace",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
      on_error: run
      workspace: worktree
`,
			want: "condition.workspace must be",
		},
		{
			name: "invalid env name",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
      on_error: run
      env:
        BAD-NAME: value
`,
			want: "invalid name",
		},
		{
			name: "invalid inherit_env",
			body: `    condition:
      command: ["sh", "-c", "exit 0"]
      on_error: run
      inherit_env: all
`,
			want: "condition.inherit_env must be",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeBeeYAML(t, root, "presenter", conditionBee(tt.body))
			_, _, err := colony.LoadBee(root, "presenter")
			if err == nil {
				t.Fatal("expected a load error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestLoadBeeRejectsConditionOnTaskDispatch(t *testing.T) {
	root := t.TempDir()
	writeBeeYAML(t, root, "builder", `role: builder
adapter: cursor
prompt_template: builder.md
subscribes:
  - type: SIGNAL
    kind: task.ready
    dispatch: task
    condition:
      command: ["sh", "-c", "exit 0"]
      on_error: run
`)
	_, _, err := colony.LoadBee(root, "builder")
	if err == nil || !strings.Contains(err.Error(), "only allowed on a direct subscription") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadBeeAcceptsConditionOnAnalysisRule(t *testing.T) {
	root := t.TempDir()
	writeBeeYAML(t, root, "analyst", `role: analyst
adapter: cursor
prompt_template: analyst.md
subscribes:
  - type: SIGNAL
    kind: trail.work.completed
    dispatch: direct
    purpose: analysis
    condition:
      command: ["sh", "-c", "exit 0"]
      timeout: 20s
      on_error: skip
      workspace: trace
      inherit_env: bee
`)
	bee, _, err := colony.LoadBee(root, "analyst")
	if err != nil {
		t.Fatal(err)
	}
	cond := bee.Subscribes[0].Condition
	if cond == nil {
		t.Fatal("analysis condition was not loaded")
	}
	timeout, err := cond.TimeoutDuration()
	if err != nil {
		t.Fatal(err)
	}
	if timeout != 20*time.Second {
		t.Fatalf("timeout = %s", timeout)
	}
}

func TestDirectReactionsCarryWinningRuleIndex(t *testing.T) {
	bees := map[string]colony.Bee{"presenter": {
		Role: "presenter",
		Subscribes: []colony.SubscriptionRule{
			{EventRule: colony.EventRule{Type: "MUTATION", Kind: "code.proposal.root"}, Dispatch: colony.DispatchDirect},
			{EventRule: colony.EventRule{Type: "MUTATION", Kind: "code.proposal.isolated"}, Dispatch: colony.DispatchDirect},
			{
				EventRule: colony.EventRule{Type: "MUTATION", Kind: "code.proposal.isolated"},
				Dispatch:  colony.DispatchDirect,
				Condition: &colony.Condition{
					Command: mustConditionCommand(t, `sh -c "exit 0"`),
					OnError: colony.ConditionOnErrorRun,
				},
			},
		},
	}}
	reactions := colony.DirectReactions(bees, protocol.EventMutation, "code.proposal.isolated")
	if len(reactions) != 1 {
		t.Fatalf("reactions = %+v", reactions)
	}
	if reactions[0].RuleIndex != 1 {
		t.Fatalf("rule index = %d, want the first matching ordinary rule", reactions[0].RuleIndex)
	}
	if reactions[0].Condition != nil {
		t.Fatal("first matching ordinary rule won, but its condition is absent")
	}
}
