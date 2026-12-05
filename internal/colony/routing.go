package colony

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/russ-p/paseka/internal/protocol"
)

// DispatchMode selects how a subscription triggers bee execution.
type DispatchMode string

const (
	DispatchTask   DispatchMode = "task"
	DispatchDirect DispatchMode = "direct"
)

// EventRule identifies a bus event by top-level type and optional payload.kind.
type EventRule struct {
	Type string `yaml:"type"`
	Kind string `yaml:"kind,omitempty"`
}

// SubscriptionRule declares which events a bee listens to and how dispatch works.
type SubscriptionRule struct {
	EventRule `yaml:",inline"`
	Dispatch  DispatchMode `yaml:"dispatch,omitempty"`
	// Purpose marks an explicitly configured analysis reaction. Analysis is the
	// only purpose an operator can configure: work is the default and closing is
	// runtime-owned. A configured analysis reaction must be a direct
	// subscription to SIGNAL/trail.work.completed, because that milestone names
	// the accepted work revision the run studies.
	Purpose protocol.ExecutionPurpose `yaml:"purpose,omitempty"`
	// Condition is an optional admission predicate evaluated before the direct
	// reaction is admitted. It is rejected on task dispatches.
	Condition *Condition `yaml:"condition,omitempty"`
}

// DirectReaction is one bee role that reacts directly to an event, with the
// admission purpose the subscription configured for that reaction and the
// winning rule's identity.
type DirectReaction struct {
	Bee       string
	Purpose   protocol.ExecutionPurpose
	RuleIndex int
	Condition *Condition
}

// AnalysisReaction reports whether the rule is an explicitly configured
// analysis reaction.
func (s SubscriptionRule) AnalysisReaction() bool {
	return s.Purpose == protocol.PurposeAnalysis
}

// PublicationRule declares which domain events a bee may emit (advisory contract).
type PublicationRule struct {
	EventRule `yaml:",inline"`
}

// EventKey is a normalized match key for routing.
type EventKey struct {
	Type protocol.EventType
	Kind string
}

// EventType parses the rule type string into a protocol event type.
func (r EventRule) EventType() (protocol.EventType, error) {
	t := strings.TrimSpace(r.Type)
	if t == "" {
		return "", fmt.Errorf("colony: event rule missing type")
	}
	typ := protocol.EventType(t)
	if !protocol.IsDomainEvent(typ) {
		return "", fmt.Errorf("colony: invalid event type %q", t)
	}
	return typ, nil
}

// Matches reports whether an event matches this rule.
func (r EventRule) Matches(evType protocol.EventType, kind string) bool {
	ruleType, err := r.EventType()
	if err != nil {
		return false
	}
	if ruleType != evType {
		return false
	}
	ruleKind := strings.TrimSpace(r.Kind)
	if ruleKind == "" {
		return true
	}
	eventKind := strings.TrimSpace(kind)
	if evType == protocol.EventMutation && (protocol.IsCodeProposalKind(ruleKind) || protocol.IsCodeProposalKind(eventKind)) {
		return protocol.CodeProposalKindsMatch(ruleKind, eventKind)
	}
	return ruleKind == eventKind
}

// ResolvedDispatch returns the effective dispatch mode for a subscription rule.
func (s SubscriptionRule) ResolvedDispatch() DispatchMode {
	if s.Dispatch != "" {
		return s.Dispatch
	}
	if strings.HasPrefix(strings.TrimSpace(s.Kind), "task.") {
		return DispatchTask
	}
	return DispatchDirect
}

// LoadAllBeesForDiagnosis reads bee YAML without proposal invariant or params
// *key* validation so doctor can report wiring issues — a retired params key
// included — on misconfigured colonies instead of failing before it names them.
// Param values are still validated: doctor must not pass a colony the runtime
// would refuse to load.
func LoadAllBeesForDiagnosis(colonyRoot string) (map[string]Bee, error) {
	return loadAllBees(colonyRoot, loadDiagnosis)
}

// LoadAllBees reads every .paseka/bees/<role>.yaml (excluding *.local.yaml).
func LoadAllBees(colonyRoot string) (map[string]Bee, error) {
	return loadAllBees(colonyRoot, loadStrict)
}

func loadAllBees(colonyRoot string, mode beeLoadMode) (map[string]Bee, error) {
	dir := BeesDir(colonyRoot)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]Bee{}, nil
		}
		return nil, fmt.Errorf("colony: list bees: %w", err)
	}
	out := make(map[string]Bee)
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".local.yaml") {
			continue
		}
		role := strings.TrimSuffix(name, ".yaml")
		bee, _, err := loadBee(colonyRoot, role, mode)
		if err != nil {
			return nil, err
		}
		out[role] = bee
	}
	return out, nil
}

// ValidateEventRules checks subscription and publication rules at load time.
func (b Bee) ValidateEventRules() error {
	for i, sub := range b.Subscribes {
		if _, err := sub.EventType(); err != nil {
			return fmt.Errorf("colony: bee %q subscribes[%d]: %w", b.Role, i, err)
		}
		switch sub.ResolvedDispatch() {
		case DispatchTask, DispatchDirect:
		default:
			return fmt.Errorf("colony: bee %q subscribes[%d]: invalid dispatch %q", b.Role, i, sub.Dispatch)
		}
		if err := validateSubscriptionPurpose(sub); err != nil {
			return fmt.Errorf("colony: bee %q subscribes[%d]: %w", b.Role, i, err)
		}
		if err := validateSubscriptionCondition(sub); err != nil {
			return fmt.Errorf("colony: bee %q subscribes[%d]: %w", b.Role, i, err)
		}
	}
	for i, pub := range b.Publishes {
		if _, err := pub.EventType(); err != nil {
			return fmt.Errorf("colony: bee %q publishes[%d]: %w", b.Role, i, err)
		}
	}
	return b.CompletionContract.ValidateCompletionContract(b.Role)
}

// CanHandleTaskReady reports whether a bee is allowed to execute task.ready dispatches.
// Empty subscribes means backward-compatible allow-all.
func (b Bee) CanHandleTaskReady() bool {
	if len(b.Subscribes) == 0 {
		return true
	}
	for _, sub := range b.Subscribes {
		if sub.ResolvedDispatch() != DispatchTask {
			continue
		}
		if sub.Matches(protocol.EventSignal, string(protocol.TaskEventReady)) {
			return true
		}
	}
	return false
}

// DirectSubscribers returns bee roles with a direct subscription matching the event.
// Platform observations — seed and pause/resume reports, and the cue ingress
// record — describe an admission decision rather than work, so they never wake
// a Bee however broadly a subscription matches.
func DirectSubscribers(bees map[string]Bee, evType protocol.EventType, kind string) []string {
	reactions := DirectReactions(bees, evType, kind)
	roles := make([]string, 0, len(reactions))
	for _, reaction := range reactions {
		roles = append(roles, reaction.Bee)
	}
	return roles
}

// DirectReactions returns the direct reactions for an event, including the
// admission purpose each subscription configured. A configured analysis
// reaction wins over a broader ordinary subscription on the same Bee, so the
// studied milestone is never silently downgraded to work.
func DirectReactions(bees map[string]Bee, evType protocol.EventType, kind string) []DirectReaction {
	if protocol.IsPlatformObservation(kind) {
		return nil
	}
	roles := make([]string, 0, len(bees))
	for role := range bees {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	var out []DirectReaction
	for _, role := range roles {
		bee := bees[role]
		if reaction, ok := directReactionForBee(bee, evType, kind); ok {
			reaction.Bee = role
			out = append(out, reaction)
		}
	}
	return out
}

// DirectReactionForBee picks the winning direct rule for one Bee. A configured
// analysis rule wins over an ordinary rule; otherwise the first matching
// ordinary rule in YAML order wins. The caller sets Bee on the result.
func DirectReactionForBee(bee Bee, evType protocol.EventType, kind string) (DirectReaction, bool) {
	return directReactionForBee(bee, evType, kind)
}

// directReactionForBee picks the winning direct rule for one Bee. A configured
// analysis rule wins over an ordinary rule; otherwise the first matching
// ordinary rule in YAML order wins.
func directReactionForBee(bee Bee, evType protocol.EventType, kind string) (DirectReaction, bool) {
	ordinaryIndex := -1
	for i := range bee.Subscribes {
		sub := &bee.Subscribes[i]
		if sub.ResolvedDispatch() != DispatchDirect || !sub.Matches(evType, kind) {
			continue
		}
		if sub.AnalysisReaction() {
			return DirectReaction{
				Purpose:   protocol.PurposeAnalysis,
				RuleIndex: i,
				Condition: cloneCondition(sub.Condition),
			}, true
		}
		if ordinaryIndex < 0 {
			ordinaryIndex = i
		}
	}
	if ordinaryIndex < 0 {
		return DirectReaction{}, false
	}
	sub := bee.Subscribes[ordinaryIndex]
	return DirectReaction{
		Purpose:   protocol.PurposeWork,
		RuleIndex: ordinaryIndex,
		Condition: cloneCondition(sub.Condition),
	}, true
}

// cloneCondition copies a condition block so a DirectReaction does not alias the
// registry-backed bee slice.
func cloneCondition(c *Condition) *Condition {
	if c == nil {
		return nil
	}
	copied := *c
	if c.Timeout != nil {
		timeout := *c.Timeout
		copied.Timeout = &timeout
	}
	if len(c.Env) > 0 {
		copied.Env = make(map[string]string, len(c.Env))
		for name, value := range c.Env {
			copied.Env[name] = value
		}
	}
	return &copied
}

// validateSubscriptionCondition enforces direct-only conditions and the strict
// condition schema.
func validateSubscriptionCondition(sub SubscriptionRule) error {
	if sub.Condition == nil {
		return nil
	}
	if sub.ResolvedDispatch() != DispatchDirect {
		return fmt.Errorf("condition is only allowed on a direct subscription")
	}
	return ValidateCondition(sub.Condition)
}

// validateSubscriptionPurpose keeps the configured purpose vocabulary honest.
// Only analysis may be configured; work is the ordinary default and closing is
// runtime-owned. Analysis needs the completion milestone that names the studied
// revision, so it is accepted only on a direct trail.work.completed rule.
func validateSubscriptionPurpose(sub SubscriptionRule) error {
	purpose := sub.Purpose
	if purpose == "" {
		return nil
	}
	if !protocol.IsKnownExecutionPurpose(purpose) {
		return fmt.Errorf("unsupported subscription purpose %q", purpose)
	}
	if purpose != protocol.PurposeAnalysis {
		return fmt.Errorf("subscription purpose %q is runtime-owned and cannot be configured", purpose)
	}
	if sub.ResolvedDispatch() != DispatchDirect {
		return fmt.Errorf("analysis subscription must use dispatch direct")
	}
	evType, err := sub.EventType()
	if err != nil {
		return err
	}
	if evType != protocol.EventSignal || strings.TrimSpace(sub.Kind) != protocol.SignalTrailWorkCompleted {
		return fmt.Errorf("analysis subscription must listen to SIGNAL/%s", protocol.SignalTrailWorkCompleted)
	}
	return nil
}

// DeclaresPublish reports whether a bee declares the given event in publishes (advisory).
func (b Bee) DeclaresPublish(evType protocol.EventType, kind string) bool {
	if len(b.Publishes) == 0 {
		return true
	}
	return b.ExplicitlyDeclaresPublish(evType, kind)
}

// DeclaresCodeProposalIsolated reports whether publishes includes isolated or alias code.proposal.
func (b Bee) DeclaresCodeProposalIsolated() bool {
	return b.ExplicitlyDeclaresPublish(protocol.EventMutation, string(protocol.MutationCodeProposal)) ||
		b.ExplicitlyDeclaresPublish(protocol.EventMutation, string(protocol.MutationCodeProposalIsolated))
}

// DeclaresCodeProposalRoot reports whether publishes includes code.proposal.root.
func (b Bee) DeclaresCodeProposalRoot() bool {
	return b.ExplicitlyDeclaresPublish(protocol.EventMutation, string(protocol.MutationCodeProposalRoot))
}

// ExplicitlyDeclaresPublish reports whether the bee lists the event in publishes.
// Empty publishes returns false (unlike DeclaresPublish advisory semantics).
func (b Bee) ExplicitlyDeclaresPublish(evType protocol.EventType, kind string) bool {
	if len(b.Publishes) == 0 {
		return false
	}
	for _, pub := range b.Publishes {
		if pub.Matches(evType, kind) {
			return true
		}
	}
	return false
}

// AnyBeeDeclaresPublish reports whether any bee explicitly lists the event in publishes.
func AnyBeeDeclaresPublish(bees map[string]Bee, evType protocol.EventType, kind string) bool {
	for _, bee := range bees {
		if bee.ExplicitlyDeclaresPublish(evType, kind) {
			return true
		}
	}
	return false
}

// BeeYAMLPath returns the path to a bee config file.
func BeeYAMLPath(colonyRoot, role string) string {
	return filepath.Join(BeesDir(colonyRoot), role+".yaml")
}
