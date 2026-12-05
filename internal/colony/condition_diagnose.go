package colony

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/russ-p/paseka/internal/protocol"
)

// ConditionDiagnosis groups the operator-facing findings for subscription
// conditions. A finding is a warning rather than an error because a condition
// is optional configuration: only the condition schema and direct-only rule are
// load errors.
type ConditionDiagnosis struct {
	Warnings   []string
	Advisories []string
}

// ConditionScriptRef is one script-like command argument a condition would run.
// Path is the argument after CONFIG_ROOT substitution; Pinned reports whether
// it stays inside the configuration root, which is what makes it portable with
// a snapshot, Nuc, or export.
type ConditionScriptRef struct {
	Argument string
	Path     string
	Pinned   bool
}

// ConditionScriptReferences returns the script files a condition command names.
// It shares the same argv rendering and path heuristic doctor uses, so a
// portability check and a doctor finding cannot disagree about which file the
// runtime would execute. Inline commands such as ["sh", "-c", "exit 0"] produce
// no reference.
func ConditionScriptReferences(condition *Condition, configRoot string) ([]ConditionScriptRef, error) {
	if condition == nil || !condition.Command.IsSet() {
		return nil, nil
	}
	argv, err := condition.Command.RenderCommand(CommandVars{ConfigRoot: configRoot})
	if err != nil || len(argv) == 0 {
		return nil, err
	}

	seen := make(map[string]struct{})
	var refs []ConditionScriptRef
	for i, arg := range argv {
		if !looksLikeConditionScript(arg, i == 0, configRoot) {
			continue
		}
		if _, ok := seen[arg]; ok {
			continue
		}
		seen[arg] = struct{}{}
		path, pinned := resolveConditionScriptPath(arg, configRoot)
		refs = append(refs, ConditionScriptRef{Argument: arg, Path: path, Pinned: pinned})
	}
	return refs, nil
}

// DiagnoseSubscriptionConditions checks condition-bearing subscription rules
// that loaded successfully. Load-time defects are already errors from
// LoadAllBeesForDiagnosis; this function reports the dangerous-but-legal cases
// and the script files the runtime would fail to run.
//
// The pinned configuration root is Context.ConfigRootPath: a bound trail's
// frozen snapshot, or the colony checkout for an unbound trail. A condition
// script is expected to live in that tree, normally under .paseka/conditions.
func DiagnoseSubscriptionConditions(ctx Context, bees map[string]Bee) ConditionDiagnosis {
	configRoot := ctx.ConfigRootPath()
	var diagnosis ConditionDiagnosis
	hasCondition := false

	for _, role := range sortedBeeRoles(bees) {
		bee := bees[role]
		bee.Role = role
		gatePublishes := gateLikePublications(bee)
		for i, sub := range bee.Subscribes {
			if sub.Condition == nil {
				continue
			}
			hasCondition = true
			prefix := fmt.Sprintf("colony: bee %q subscribes[%d]: condition", role, i)

			if warning := diagnoseMandatoryCondition(prefix, sub); warning != "" {
				diagnosis.Warnings = append(diagnosis.Warnings, warning)
			}
			if warning := diagnoseWildcardCondition(prefix, sub); warning != "" {
				diagnosis.Warnings = append(diagnosis.Warnings, warning)
			}
			if len(gatePublishes) > 0 {
				diagnosis.Warnings = append(diagnosis.Warnings, fmt.Sprintf(
					"%s is on a Bee that publishes %s, which looks like a mandatory review/commit gate; a false verdict could silently remove a required step",
					prefix, strings.Join(gatePublishes, ", "),
				))
			}
			diagnosis.Warnings = append(diagnosis.Warnings, diagnoseConditionScripts(prefix, sub.Condition, configRoot)...)
		}
	}

	if hasCondition {
		diagnosis.Advisories = append(diagnosis.Advisories,
			"subscription condition scripts are checked only for location, readability, and executability; doctor does not validate predicate semantics, so a warning-free condition is not a promise that the script's verdict is correct",
		)
	}
	return diagnosis
}

func diagnoseMandatoryCondition(prefix string, sub SubscriptionRule) string {
	evType, err := sub.EventType()
	if err != nil {
		return ""
	}
	kind := strings.TrimSpace(sub.Kind)
	if evType != protocol.EventVerification {
		return ""
	}
	switch kind {
	case string(protocol.VerificationFailed), string(protocol.VerificationSuccess), string(protocol.TaskEventCompleted):
		return fmt.Sprintf(
			"%s is on mandatory kind %q; a false verdict silently removes a required review, commit, or completion step",
			prefix, kind,
		)
	default:
		return ""
	}
}

func diagnoseWildcardCondition(prefix string, sub SubscriptionRule) string {
	if strings.TrimSpace(sub.Kind) != "" {
		return ""
	}
	return fmt.Sprintf(
		"%s is on a wildcard %s rule with no kind; the predicate would run on every %s event, so narrow the rule to an explicit kind",
		prefix, sub.Type, sub.Type,
	)
}

// gateLikePublications names the publication rules that an optional filter must
// not be able to suppress: verification outcomes and code proposals both advance
// a mandatory review, commit, or completion gate.
func gateLikePublications(bee Bee) []string {
	var out []string
	for _, pub := range bee.Publishes {
		evType, err := pub.EventType()
		if err != nil {
			continue
		}
		kind := strings.TrimSpace(pub.Kind)
		switch evType {
		case protocol.EventVerification:
			out = append(out, publicationName(evType, kind))
		case protocol.EventMutation:
			if kind == "" || protocol.IsCodeProposalKind(kind) {
				out = append(out, publicationName(evType, kind))
			}
		}
	}
	sort.Strings(out)
	return out
}

func publicationName(evType protocol.EventType, kind string) string {
	if kind == "" {
		kind = "*"
	}
	return string(evType) + "/" + kind
}

// diagnoseConditionScripts reports every path-like command argument that looks
// like a condition script. A command such as ["sh", "-c", "exit 0"] is a
// predicate with no script file and produces no finding.
func diagnoseConditionScripts(prefix string, condition *Condition, configRoot string) []string {
	refs, err := ConditionScriptReferences(condition, configRoot)
	if err != nil {
		return nil
	}
	var warnings []string
	for _, ref := range refs {
		if warning := diagnoseConditionScript(prefix, ref.Argument, configRoot); warning != "" {
			warnings = append(warnings, warning)
		}
	}
	return warnings
}

// looksLikeConditionScript distinguishes a script argument from a bare program
// name, a flag, or an inline shell command. The first token is the program, so
// it counts only when it is visibly a script, an explicit non-system path, or
// lives under the configuration tree; a later token counts when it is an
// explicit path or has a script suffix.
func looksLikeConditionScript(arg string, first bool, configRoot string) bool {
	value := strings.TrimSpace(arg)
	if value == "" || strings.HasPrefix(value, "-") {
		return false
	}
	if strings.ContainsAny(value, " \t\n") {
		return false
	}
	if strings.ContainsRune(value, '$') {
		// An unresolved host or command variable is not a path doctor can
		// inspect without inventing a value.
		return false
	}
	hasPath := strings.ContainsRune(value, '/')
	hasScriptExt := isConditionScriptExt(filepath.Ext(value))
	if !first {
		return hasPath || hasScriptExt
	}
	if hasScriptExt {
		return true
	}
	if !hasPath {
		return false
	}
	if pathWithinRoot(configRoot, value) {
		return true
	}
	// An interpreter or tool under a system bin directory is not a condition
	// script. Any other explicit path is a candidate, including one outside the
	// pinned configuration root that doctor should warn about.
	return !isSystemCommandPath(value)
}

func isSystemCommandPath(path string) bool {
	cleaned := filepath.Clean(path)
	for _, dir := range []string{"/bin", "/sbin", "/usr/bin", "/usr/sbin", "/usr/local/bin", "/usr/local/sbin"} {
		if filepath.Dir(cleaned) == dir {
			return true
		}
	}
	return false
}

func isConditionScriptExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".sh", ".bash", ".zsh", ".ksh", ".py", ".rb", ".pl", ".php", ".js", ".ts":
		return true
	default:
		return false
	}
}

func diagnoseConditionScript(prefix, script, configRoot string) string {
	path, pinned := resolveConditionScriptPath(script, configRoot)
	if !pinned {
		return fmt.Sprintf(
			"%s script %q resolves outside the pinned configuration root %q; move it under .paseka/conditions and reference it with $CONFIG_ROOT",
			prefix, script, configRoot,
		)
	}

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("%s script %q is missing; create it under the pinned configuration tree", prefix, script)
		}
		return fmt.Sprintf("%s script %q cannot be inspected: %v", prefix, script, err)
	}
	if info.IsDir() {
		return fmt.Sprintf("%s script %q is a directory, not a script file", prefix, script)
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Sprintf("%s script %q is not readable: %v; make it readable by the runtime user", prefix, script, err)
	}
	_ = file.Close()
	if info.Mode()&0o111 == 0 {
		return fmt.Sprintf("%s script %q is not executable; make it executable (chmod +x %s)", prefix, script, path)
	}
	return ""
}

func resolveConditionScriptPath(script, configRoot string) (path string, pinned bool) {
	cleaned := filepath.Clean(script)
	if !filepath.IsAbs(cleaned) {
		// A relative path is resolved by the runtime against its workspace,
		// not against the configuration snapshot, so it is not pinned even
		// when the same relative name happens to exist under the root.
		return filepath.Join(configRoot, cleaned), false
	}
	return cleaned, pathWithinRoot(configRoot, cleaned)
}

func pathWithinRoot(root, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
