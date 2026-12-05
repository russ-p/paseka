package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDoctorReportsConditionLoadErrorsAsErrors pins that an impossible
// condition stays a load error in doctor's Issues section instead of being
// downgraded to a warning about optional configuration.
func TestDoctorReportsConditionLoadErrorsAsErrors(t *testing.T) {
	repo := setupSkillsCLI(t)
	bee := `role: presenter
adapter: cursor
prompt_template: presenter.md
subscribes:
  - type: MUTATION
    kind: code.proposal.isolated
    dispatch: direct
    condition:
      command: ["sh", "-c", "exit 0"]
      on_error: fail
`
	if err := os.WriteFile(filepath.Join(repo, ".paseka", "bees", "presenter.yaml"), []byte(bee), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _ := runCLI(t, "doctor", "-C", repo)
	issues := doctorSection(out, "Issues")
	if !strings.Contains(issues, "condition.on_error") {
		t.Fatalf("condition load error missing from Issues:\n%s", out)
	}
	warnings := doctorSection(out, "Warnings")
	if strings.Contains(warnings, "condition.on_error") {
		t.Fatalf("condition load error was downgraded to a warning:\n%s", out)
	}
}

func doctorSection(out, name string) string {
	marker := name + ":"
	start := strings.Index(out, marker)
	if start < 0 {
		return ""
	}
	section := out[start+len(marker):]
	for _, next := range []string{"Issues:", "Warnings:", "Advisories:"} {
		if i := strings.Index(section, next); i >= 0 {
			section = section[:i]
		}
	}
	return section
}
