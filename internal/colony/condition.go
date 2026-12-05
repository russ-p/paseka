package colony

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	// DefaultConditionTimeout bounds a subscription condition that declares no
	// timeout. It is deliberately short: a condition runs on the routing hot
	// path, before any admission, so a hung predicate holds a reaction.
	DefaultConditionTimeout = 10 * time.Second
	// MaxConditionTimeout is the longest a condition may run. A condition is a
	// relevance check, not a build step.
	MaxConditionTimeout = 2 * time.Minute

	// ConditionOnErrorRun admits the reaction when the predicate could not
	// answer.
	ConditionOnErrorRun = "run"
	// ConditionOnErrorSkip drops the reaction when the predicate could not
	// answer.
	ConditionOnErrorSkip = "skip"

	// ConditionWorkspaceColony evaluates the predicate at the colony (or fork)
	// root plus the sector path.
	ConditionWorkspaceColony = "colony"
	// ConditionWorkspaceTrace evaluates the predicate at the trace worktree
	// plus the sector path, without ever creating the worktree.
	ConditionWorkspaceTrace = "trace"

	// ConditionInheritEnvNone is the default: the producing Bee's declared
	// environment and adapter credential are not inherited.
	ConditionInheritEnvNone = "none"
	// ConditionInheritEnvBee opts in to the producing Bee's declared
	// environment and credential.
	ConditionInheritEnvBee = "bee"
)

// Condition is a subscription admission predicate. The runtime runs the
// command when its rule matches an event: exit 0 admits the reaction, exit 1
// skips it, and anything else is an error governed by OnError.
//
// The block is deliberately strict. Unknown keys fail colony load so a typo
// cannot silently broaden a rule, and a bare string is rejected so a later
// declarative predicate can be added without a migration.
type Condition struct {
	Command Command `yaml:"command,omitempty"`
	// Timeout is a duration string. Absent means DefaultConditionTimeout; an
	// explicit zero, negative, or over-limit value is a load error.
	Timeout *string `yaml:"timeout,omitempty"`
	// OnError is required: run or skip.
	OnError string `yaml:"on_error,omitempty"`
	// Workspace is colony (default) or trace.
	Workspace string `yaml:"workspace,omitempty"`
	// Env declares literals or host references for the condition process.
	Env map[string]string `yaml:"env,omitempty"`
	// InheritEnv is none (default) or bee.
	InheritEnv string `yaml:"inherit_env,omitempty"`
}

// conditionKeys is the complete accepted key set. It exists separately from the
// struct so an unknown key is named before a typo can broaden a rule.
var conditionKeys = map[string]struct{}{
	"command":     {},
	"timeout":     {},
	"on_error":    {},
	"workspace":   {},
	"env":         {},
	"inherit_env": {},
}

var conditionEnvNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// UnmarshalYAML decodes the condition block strictly. yaml.v3 does not reject
// unknown keys by default, so a mapping is inspected before it is decoded.
func (c *Condition) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("condition: must be a mapping, not a bare value")
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		key := strings.TrimSpace(value.Content[i].Value)
		if _, ok := conditionKeys[key]; !ok {
			return fmt.Errorf("condition: unknown key %q", key)
		}
	}
	type rawCondition Condition
	var decoded rawCondition
	if err := value.Decode(&decoded); err != nil {
		return err
	}
	*c = Condition(decoded)
	return nil
}

// TimeoutDuration resolves the condition timeout, applying the default when
// absent and enforcing the maximum.
func (c *Condition) TimeoutDuration() (time.Duration, error) {
	if c == nil || c.Timeout == nil {
		return DefaultConditionTimeout, nil
	}
	s := strings.TrimSpace(*c.Timeout)
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("condition.timeout must be a duration string (e.g. 10s, 2m)")
	}
	if d <= 0 {
		return 0, fmt.Errorf("condition.timeout must be a positive duration (got %q)", *c.Timeout)
	}
	if d > MaxConditionTimeout {
		return 0, fmt.Errorf("condition.timeout must not exceed %s (got %q)", MaxConditionTimeout, *c.Timeout)
	}
	return d, nil
}

// ResolvedWorkspace returns the effective condition workspace.
func (c *Condition) ResolvedWorkspace() string {
	if c == nil {
		return ConditionWorkspaceColony
	}
	ws := strings.TrimSpace(c.Workspace)
	if ws == "" {
		return ConditionWorkspaceColony
	}
	return ws
}

// ResolvedInheritEnv returns the effective environment inheritance mode.
func (c *Condition) ResolvedInheritEnv() string {
	if c == nil {
		return ConditionInheritEnvNone
	}
	mode := strings.TrimSpace(c.InheritEnv)
	if mode == "" {
		return ConditionInheritEnvNone
	}
	return mode
}

// DeclaredEnv returns the bee's declared params.env map, if any. It is the
// environment a condition may inherit with `inherit_env: bee`.
func (b Bee) DeclaredEnv() map[string]string {
	env, _ := envParam(b.Params, "env")
	return env
}

// ValidateCondition rejects an impossible or incomplete condition block.
func ValidateCondition(c *Condition) error {
	if c == nil {
		return nil
	}
	if !c.Command.IsSet() {
		return fmt.Errorf("condition.command is required")
	}
	if _, err := c.TimeoutDuration(); err != nil {
		return err
	}
	if err := validateConditionOnError(c.OnError); err != nil {
		return err
	}
	if err := validateConditionWorkspace(c.Workspace); err != nil {
		return err
	}
	if err := validateConditionInheritEnv(c.InheritEnv); err != nil {
		return err
	}
	return validateConditionEnv(c.Env)
}

func validateConditionOnError(value string) error {
	switch strings.TrimSpace(value) {
	case ConditionOnErrorRun, ConditionOnErrorSkip:
		return nil
	case "":
		return fmt.Errorf("condition.on_error is required (run or skip)")
	default:
		return fmt.Errorf("condition.on_error must be %q or %q (got %q)", ConditionOnErrorRun, ConditionOnErrorSkip, value)
	}
}

func validateConditionWorkspace(value string) error {
	switch strings.TrimSpace(value) {
	case "", ConditionWorkspaceColony, ConditionWorkspaceTrace:
		return nil
	default:
		return fmt.Errorf("condition.workspace must be %q or %q (got %q)", ConditionWorkspaceColony, ConditionWorkspaceTrace, value)
	}
}

func validateConditionInheritEnv(value string) error {
	switch strings.TrimSpace(value) {
	case "", ConditionInheritEnvNone, ConditionInheritEnvBee:
		return nil
	default:
		return fmt.Errorf("condition.inherit_env must be %q or %q (got %q)", ConditionInheritEnvNone, ConditionInheritEnvBee, value)
	}
}

func validateConditionEnv(env map[string]string) error {
	for name, value := range env {
		if !conditionEnvNameRE.MatchString(strings.TrimSpace(name)) {
			return fmt.Errorf("condition.env has an invalid name %q", name)
		}
		if strings.ContainsRune(value, '\x00') {
			return fmt.Errorf("condition.env %q contains a NUL byte", name)
		}
	}
	return nil
}
