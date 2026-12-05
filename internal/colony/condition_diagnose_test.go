package colony_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/russ-p/paseka/internal/colony"
)

func conditionBeeWithRule(evType, kind string, command colony.Command) colony.Bee {
	return colony.Bee{
		Role: "presenter",
		Subscribes: []colony.SubscriptionRule{{
			EventRule: colony.EventRule{Type: evType, Kind: kind},
			Dispatch:  colony.DispatchDirect,
			Condition: &colony.Condition{
				Command: command,
				OnError: colony.ConditionOnErrorRun,
			},
		}},
	}
}

func writeConditionScript(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func conditionScriptCommand(t *testing.T, paths ...string) colony.Command {
	t.Helper()
	args := make([]string, 0, len(paths)+1)
	args = append(args, "sh")
	args = append(args, paths...)
	return mustConditionCommand(t, "["+quotedYAMLList(args)+"]")
}

func quotedYAMLList(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = `"` + strings.ReplaceAll(value, `"`, `\"`) + `"`
	}
	return strings.Join(quoted, ", ")
}

func TestDiagnoseSubscriptionConditionsReportsScriptFindings(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, root string) string
		want  string
	}{
		{
			name: "missing",
			setup: func(t *testing.T, root string) string {
				return filepath.Join(root, ".paseka", "conditions", "missing.sh")
			},
			want: "is missing",
		},
		{
			name: "unreadable",
			setup: func(t *testing.T, root string) string {
				path := filepath.Join(root, ".paseka", "conditions", "unreadable.sh")
				writeConditionScript(t, path, "#!/bin/sh\nexit 0\n", 0o000)
				return path
			},
			want: "is not readable",
		},
		{
			name: "non-executable",
			setup: func(t *testing.T, root string) string {
				path := filepath.Join(root, ".paseka", "conditions", "not-executable.sh")
				writeConditionScript(t, path, "#!/bin/sh\nexit 0\n", 0o644)
				return path
			},
			want: "is not executable",
		},
		{
			name: "outside pinned root",
			setup: func(t *testing.T, root string) string {
				outside := t.TempDir()
				path := filepath.Join(outside, "outside.sh")
				writeConditionScript(t, path, "#!/bin/sh\nexit 0\n", 0o755)
				return path
			},
			want: "outside the pinned configuration root",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			script := tt.setup(t, root)
			ctx := colony.Context{ColonyRoot: root}
			bees := map[string]colony.Bee{
				"presenter": conditionBeeWithRule("MUTATION", "code.proposal.isolated", conditionScriptCommand(t, script)),
			}

			diagnosis := colony.DiagnoseSubscriptionConditions(ctx, bees)
			if len(diagnosis.Warnings) != 1 {
				t.Fatalf("warnings = %v, want one", diagnosis.Warnings)
			}
			if !strings.Contains(diagnosis.Warnings[0], tt.want) {
				t.Fatalf("warning = %q, want %q", diagnosis.Warnings[0], tt.want)
			}
		})
	}
}

func TestDiagnoseSubscriptionConditionsWarnsMandatoryKinds(t *testing.T) {
	for _, kind := range []string{"verification.failed", "verification.success", "task.completed"} {
		t.Run(kind, func(t *testing.T) {
			ctx := colony.Context{ColonyRoot: t.TempDir()}
			bees := map[string]colony.Bee{
				"receiver": conditionBeeWithRule("VERIFICATION", kind, mustConditionCommand(t, `sh -c "exit 0"`)),
			}

			diagnosis := colony.DiagnoseSubscriptionConditions(ctx, bees)
			if len(diagnosis.Warnings) != 1 {
				t.Fatalf("warnings = %v, want one", diagnosis.Warnings)
			}
			if !strings.Contains(diagnosis.Warnings[0], "mandatory kind") {
				t.Fatalf("warning = %q, want a mandatory-kind finding", diagnosis.Warnings[0])
			}
		})
	}
}

func TestDiagnoseSubscriptionConditionsWarnsGatePublishingBee(t *testing.T) {
	tests := []struct {
		name     string
		publish  colony.PublicationRule
		wantKind string
	}{
		{
			name:     "verification completion",
			publish:  colony.PublicationRule{EventRule: colony.EventRule{Type: "VERIFICATION", Kind: "task.completed"}},
			wantKind: "VERIFICATION/task.completed",
		},
		{
			name:     "verification outcome",
			publish:  colony.PublicationRule{EventRule: colony.EventRule{Type: "VERIFICATION", Kind: "verification.failed"}},
			wantKind: "VERIFICATION/verification.failed",
		},
		{
			name:     "code proposal gate",
			publish:  colony.PublicationRule{EventRule: colony.EventRule{Type: "MUTATION", Kind: "code.proposal.isolated"}},
			wantKind: "MUTATION/code.proposal.isolated",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := colony.Context{ColonyRoot: t.TempDir()}
			bee := conditionBeeWithRule("MUTATION", "code.proposal.isolated", mustConditionCommand(t, `sh -c "exit 0"`))
			bee.Publishes = []colony.PublicationRule{tt.publish}
			bees := map[string]colony.Bee{"gatekeeper": bee}

			diagnosis := colony.DiagnoseSubscriptionConditions(ctx, bees)
			if len(diagnosis.Warnings) != 1 {
				t.Fatalf("warnings = %v, want one", diagnosis.Warnings)
			}
			if !strings.Contains(diagnosis.Warnings[0], tt.wantKind) {
				t.Fatalf("warning = %q, want %q", diagnosis.Warnings[0], tt.wantKind)
			}
			if !strings.Contains(diagnosis.Warnings[0], "mandatory review/commit gate") {
				t.Fatalf("warning = %q, want a gate finding", diagnosis.Warnings[0])
			}
		})
	}
}

func TestDiagnoseSubscriptionConditionsWarnsWildcardRule(t *testing.T) {
	ctx := colony.Context{ColonyRoot: t.TempDir()}
	bees := map[string]colony.Bee{
		"presenter": conditionBeeWithRule("MUTATION", "", mustConditionCommand(t, `sh -c "exit 0"`)),
	}

	diagnosis := colony.DiagnoseSubscriptionConditions(ctx, bees)
	if len(diagnosis.Warnings) != 1 {
		t.Fatalf("warnings = %v, want one", diagnosis.Warnings)
	}
	if !strings.Contains(diagnosis.Warnings[0], "wildcard") {
		t.Fatalf("warning = %q, want a wildcard finding", diagnosis.Warnings[0])
	}
}

func TestDiagnoseSubscriptionConditionsCleanOptionalReaction(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, ".paseka", "conditions", "diff-large.sh")
	writeConditionScript(t, script, "#!/bin/sh\nexit 0\n", 0o755)
	ctx := colony.Context{ColonyRoot: root}
	bees := map[string]colony.Bee{
		"presenter": conditionBeeWithRule("MUTATION", "code.proposal.isolated", conditionScriptCommand(t, "$CONFIG_ROOT/.paseka/conditions/diff-large.sh")),
	}

	diagnosis := colony.DiagnoseSubscriptionConditions(ctx, bees)
	if len(diagnosis.Warnings) != 0 {
		t.Fatalf("safe condition produced warnings: %v", diagnosis.Warnings)
	}
	if len(diagnosis.Advisories) != 1 {
		t.Fatalf("advisories = %v, want the semantics caveat", diagnosis.Advisories)
	}
	if !strings.Contains(diagnosis.Advisories[0], "does not validate predicate semantics") {
		t.Fatalf("advisory = %q", diagnosis.Advisories[0])
	}
}

func TestDiagnoseSubscriptionConditionsColonyWithoutConditionsIsClean(t *testing.T) {
	ctx := colony.Context{ColonyRoot: t.TempDir()}
	bees := map[string]colony.Bee{
		"presenter": {
			Role: "presenter",
			Subscribes: []colony.SubscriptionRule{{
				EventRule: colony.EventRule{Type: "MUTATION", Kind: "code.proposal.isolated"},
				Dispatch:  colony.DispatchDirect,
			}},
		},
	}

	diagnosis := colony.DiagnoseSubscriptionConditions(ctx, bees)
	if len(diagnosis.Warnings) != 0 || len(diagnosis.Advisories) != 0 {
		t.Fatalf("colony without conditions produced findings: %+v", diagnosis)
	}
}
