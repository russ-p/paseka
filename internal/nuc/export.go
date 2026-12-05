package nuc

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/skills"
	"gopkg.in/yaml.v3"
)

// ExportFromColony builds a nuc document from an initialized colony.
func ExportFromColony(opts ExportOptions) (Document, error) {
	if opts.ColonyRoot == "" {
		return Document{}, fmt.Errorf("nuc: colony root is required")
	}

	allBees, err := colony.LoadAllBees(opts.ColonyRoot)
	if err != nil {
		return Document{}, err
	}
	if len(allBees) == 0 {
		return Document{}, fmt.Errorf("nuc: no bees found under %s", colony.BeesDir(opts.ColonyRoot))
	}

	roles, err := selectExportRoles(allBees, opts.Bees)
	if err != nil {
		return Document{}, err
	}

	manifest, err := colony.LoadColony(opts.ColonyRoot)
	if err != nil {
		return Document{}, err
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = strings.TrimSpace(manifest.Slug)
	}
	if name == "" {
		name = "colony"
	}

	doc := Document{
		APIVersion: APIVersion,
		Kind:       Kind,
		Metadata: Metadata{
			Name:        name,
			Description: strings.TrimSpace(opts.Description),
		},
		Spec: Spec{
			Bees:    make(map[string]string, len(roles)),
			Prompts: make(map[string]string),
		},
	}

	promptPaths := make(map[string]struct{})
	for _, role := range roles {
		path := colony.BeeYAMLPath(opts.ColonyRoot, role)
		data, err := os.ReadFile(path)
		if err != nil {
			return Document{}, fmt.Errorf("nuc: read bee %q: %w", role, err)
		}
		doc.Spec.Bees[role] = string(data)

		bee := allBees[role]
		if t := strings.TrimSpace(bee.PromptTemplate); t != "" {
			promptPaths[t] = struct{}{}
		}
		if t := strings.TrimSpace(bee.SystemTemplate); t != "" {
			promptPaths[t] = struct{}{}
		}
	}

	if len(promptPaths) > 0 {
		if err := exportPrompts(opts.ColonyRoot, promptPaths, doc.Spec.Prompts); err != nil {
			return Document{}, err
		}
	}

	conditionFiles, err := exportConditions(opts.ColonyRoot, roles, allBees)
	if err != nil {
		return Document{}, err
	}
	if len(conditionFiles) > 0 {
		doc.Spec.Conditions = conditionFiles
	}

	skillFiles, err := exportSkills(opts.ColonyRoot, manifest, allBees, roles, opts.Skills)
	if err != nil {
		return Document{}, err
	}
	if len(skillFiles) > 0 {
		doc.Spec.Skills = skillFiles
	}

	allCues, err := listColonyCues(opts.ColonyRoot)
	if err != nil {
		return Document{}, err
	}
	cueIDs, err := selectExportCues(allCues, opts.Cues)
	if err != nil {
		return Document{}, err
	}
	if len(cueIDs) > 0 {
		doc.Spec.Cues = make(map[string]string, len(cueIDs))
		for _, id := range cueIDs {
			doc.Spec.Cues[id] = allCues[id]
		}
	}

	return doc, nil
}

func listColonyCues(colonyRoot string) (map[string]string, error) {
	dir := colony.PasekaPath(colonyRoot, "cues")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("nuc: list cues: %w", err)
	}

	out := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".yaml")
		if err := validateCueID(id); err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("nuc: read cue %q: %w", id, err)
		}
		out[id] = string(data)
	}
	return out, nil
}

func selectExportCues(all map[string]string, filter []string) ([]string, error) {
	if len(filter) == 0 {
		if len(all) == 0 {
			return nil, nil
		}
		ids := make([]string, 0, len(all))
		for id := range all {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		return ids, nil
	}

	ids := make([]string, 0, len(filter))
	seen := make(map[string]struct{}, len(filter))
	for _, id := range filter {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if _, ok := all[id]; !ok {
			return nil, fmt.Errorf("nuc: unknown cue %q", id)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("nuc: --cues filter matched no cues")
	}
	sort.Strings(ids)
	return ids, nil
}

func selectExportRoles(all map[string]colony.Bee, filter []string) ([]string, error) {
	if len(filter) == 0 {
		roles := make([]string, 0, len(all))
		for role := range all {
			roles = append(roles, role)
		}
		sort.Strings(roles)
		return roles, nil
	}

	roles := make([]string, 0, len(filter))
	seen := make(map[string]struct{}, len(filter))
	for _, role := range filter {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		if _, ok := seen[role]; ok {
			continue
		}
		seen[role] = struct{}{}
		if _, ok := all[role]; !ok {
			return nil, fmt.Errorf("nuc: unknown bee role %q", role)
		}
		roles = append(roles, role)
	}
	if len(roles) == 0 {
		return nil, fmt.Errorf("nuc: --bees filter matched no roles")
	}
	sort.Strings(roles)
	return roles, nil
}

func exportPrompts(colonyRoot string, promptPaths map[string]struct{}, out map[string]string) error {
	promptsDir := colony.PasekaPath(colonyRoot, "prompts")
	for ref := range promptPaths {
		if err := validatePromptPath(ref); err != nil {
			return err
		}
		path := filepath.Join(promptsDir, filepath.FromSlash(ref))
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("nuc: read prompt %q: %w", ref, err)
		}
		out[ref] = string(data)
	}

	partialsDir := filepath.Join(promptsDir, "_partials")
	entries, err := os.ReadDir(partialsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("nuc: list partials: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		ref := "_partials/" + entry.Name()
		if _, ok := out[ref]; ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(partialsDir, entry.Name()))
		if err != nil {
			return fmt.Errorf("nuc: read partial %q: %w", ref, err)
		}
		out[ref] = string(data)
	}
	return nil
}

// exportConditions packs every condition script the exported bees' subscription
// rules name. A script outside the colony root or outside `.paseka/conditions/`
// refuses the export instead of producing a pack whose rule would not travel: a
// subscription must never be imported against a script the pack does not carry.
func exportConditions(colonyRoot string, roles []string, bees map[string]colony.Bee) (map[string]string, error) {
	conditionsDir := colony.PasekaPath(colonyRoot, "conditions")
	out := make(map[string]string)
	for _, role := range roles {
		bee := bees[role]
		for i, sub := range bee.Subscribes {
			if sub.Condition == nil {
				continue
			}
			refs, err := colony.ConditionScriptReferences(sub.Condition, colonyRoot)
			if err != nil {
				return nil, fmt.Errorf("nuc: bee %q subscribes[%d]: condition: %w", role, i, err)
			}
			for _, ref := range refs {
				rel, err := conditionScriptRel(conditionsDir, ref)
				if err != nil {
					return nil, fmt.Errorf("nuc: bee %q subscribes[%d]: %w", role, i, err)
				}
				if _, ok := out[rel]; ok {
					continue
				}
				info, err := os.Stat(ref.Path)
				if err != nil {
					return nil, fmt.Errorf("nuc: read condition script %q: %w", ref.Argument, err)
				}
				if !info.Mode().IsRegular() {
					return nil, fmt.Errorf("nuc: condition script %q is not a regular file", ref.Argument)
				}
				data, err := os.ReadFile(ref.Path)
				if err != nil {
					return nil, fmt.Errorf("nuc: read condition script %q: %w", ref.Argument, err)
				}
				out[rel] = string(data)
			}
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// conditionScriptRel maps one resolved reference to the pack's conditions key.
// Only files under `.paseka/conditions/` are portable in a Nuc; an outside path
// is named rather than silently dropped.
func conditionScriptRel(conditionsDir string, ref colony.ConditionScriptRef) (string, error) {
	if !ref.Pinned {
		return "", fmt.Errorf("condition script %q resolves outside the colony root; put it under .paseka/conditions", ref.Argument)
	}
	rel, err := filepath.Rel(conditionsDir, filepath.Clean(ref.Path))
	if err != nil {
		return "", fmt.Errorf("condition script %q cannot be placed under .paseka/conditions: %w", ref.Argument, err)
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("condition script %q is outside .paseka/conditions and cannot travel in a nuc", ref.Argument)
	}
	return rel, nil
}

// exportSkills packs every skill the exported roles resolve to, plus any named
// explicitly. A pack whose roles carry no skills has no skills section. The
// store's resolver is reused, so a role's pattern expands here exactly as it
// would at run time and an invalid reference refuses the export rather than
// silently omitting a procedure.
func exportSkills(
	colonyRoot string,
	manifest colony.Colony,
	allBees map[string]colony.Bee,
	roles []string,
	explicit []string,
) (map[string]map[string]string, error) {
	refs := make([]string, 0, len(explicit)+len(roles))
	for _, role := range roles {
		effective := colony.EffectiveSkillsFor(
			manifest.Defaults,
			colony.ColonyProfile{},
			colony.HomeProfileConfig{},
			role,
			allBees[role],
		)
		refs = append(refs, effective.Refs...)
	}
	refs = append(refs, explicit...)
	if len(refs) == 0 {
		return nil, nil
	}

	store, err := skills.ScanColony(colonyRoot)
	if err != nil {
		return nil, err
	}
	ledger, err := skills.LoadLedger(colonyRoot)
	if err != nil {
		return nil, err
	}
	resolution := skills.Resolve(store, ledger, refs)
	if !resolution.Valid() {
		reasons := make([]string, 0, len(resolution.Issues))
		for _, issue := range resolution.Issues {
			reasons = append(reasons, issue.Error())
		}
		return nil, fmt.Errorf("nuc: resolve skills: %s", strings.Join(reasons, "; "))
	}
	if len(resolution.Skills) == 0 {
		return nil, nil
	}

	out := make(map[string]map[string]string, len(resolution.Skills))
	for _, skill := range resolution.Skills {
		files, err := readSkillFiles(skill.Dir)
		if err != nil {
			return nil, fmt.Errorf("nuc: read skill %q: %w", skill.Name, err)
		}
		out[skill.Name] = files
	}
	return out, nil
}

// readSkillFiles reads one store entry into slash-form relative paths. Links
// are followed the way the store scan follows them, so an exported pack carries
// the bytes the store advertises.
func readSkillFiles(dir string) (map[string]string, error) {
	out := make(map[string]string)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			info, err = os.Stat(path)
			if err != nil {
				return err
			}
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// BeeTemplatePaths returns prompt_template and system_template paths from raw bee YAML.
func BeeTemplatePaths(body string) (prompt, system string, err error) {
	var fields struct {
		PromptTemplate string `yaml:"prompt_template"`
		SystemTemplate string `yaml:"system_template"`
	}
	if err := yaml.Unmarshal([]byte(body), &fields); err != nil {
		return "", "", fmt.Errorf("nuc: parse bee yaml: %w", err)
	}
	return strings.TrimSpace(fields.PromptTemplate), strings.TrimSpace(fields.SystemTemplate), nil
}
