package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/russ-p/paseka/internal/adapters"
	"github.com/russ-p/paseka/internal/hiveview"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
)

type htmlEventView struct {
	Type        string
	PayloadKind string
	CreatedAt   string
	Summary     string
	AgentID     string
	Bee         string
	TaskID      string
	Severity    string
	RawJSON     template.HTML
}

type htmlRunView struct {
	Run                 hiveview.RunView
	ModelLine           string
	DurationLine        string
	UsageLine           string
	IncludeAgentLog     bool
	AgentLog            AgentLogExport
	IncludeConversation bool
	Conversation        htmlConversationView
}

type htmlConversationView struct {
	Omitted string
	Turns   []htmlDialogueTurn
}

type htmlDialogueTurn struct {
	Role         string
	Timestamp    string
	HasTimestamp bool
	Blocks       []htmlDialogueBlock
}

type htmlDialogueBlock struct {
	Kind       string
	Text       template.HTML
	Truncated  bool
	ToolName   string
	ToolStatus string
}

type htmlPageData struct {
	Slug               string
	ColonyRoot         string
	TraceID            string
	ExportedAt         string
	LastActivityAt     string
	RunCount           int
	TaskCount          int
	Bees               string
	EnergyBudget       int
	EnergyAdded        int
	HoneyPrimary       string
	HoneySecondary     string
	LowEnergy          bool
	HasEnergy          bool
	WorktreePath       string
	WorktreeBranch     string
	WorktreeBaseSHA    string
	WorktreeCreated    string
	HasWorktree        bool
	UsageAggregateLine string
	AdmissionLine      string
	AdmissionState     string
	HasConfig          bool
	ConfigPolicy       string
	ConfigRevision     int
	InitialConfigRef   string
	ActiveConfigRef    string
	PendingConfig      string
	HasLineage         bool
	ForkOf             string
	ForkID             string
	SourceTask         string
	SourceAttempt      string
	SourceConfigRef    string
	SourceRevision     int
	SourceBaseSHA      string
	BaseSHA            string
	DeltaForm          string
	Branch             string
	Evidence           []string
	Tasks              []hiveview.TaskSummaryView
	Runs               []htmlRunView
	Events             []htmlEventView
	Conditions         runs.ConditionDecisions
	IncludeBees        bool
	IncludeColony      bool
	IncludeCues        bool
	IncludeArtifacts   bool
	IncludePatches     bool
	IncludeConfig      bool
	IncludeSkills      bool
	Skills             []RunSkillsExport
	Config             *ConfigExport
	ConfigOmissions    []string
	ConfigOmitted      int
	BeeYAML            []NamedYAML
	ColonyYAML         *NamedYAML
	CueYAML            []NamedYAML
	Artifacts          []ArtifactExport
	Patches            []PatchExport
	PatchDiagnostics   []PatchDiagnosticExport
}

// RenderHTML builds a self-contained HTML document for one trace export.
func RenderHTML(data TraceExportData) ([]byte, error) {
	page := htmlPageData{
		Slug:             data.Slug,
		ColonyRoot:       data.ColonyRoot,
		TraceID:          data.Trace.TraceID,
		ExportedAt:       formatTime(data.ExportedAt),
		LastActivityAt:   formatTime(data.Trace.LastActivityAt),
		RunCount:         data.Trace.RunCount,
		TaskCount:        data.Trace.TaskCount,
		Bees:             strings.Join(data.Trace.Bees, ", "),
		AdmissionLine:    formatAdmissionLine(data.Trace.TraceSummaryView),
		AdmissionState:   data.Trace.AdmissionState,
		ConfigPolicy:     data.Trace.ConfigPolicy,
		ConfigRevision:   data.Trace.ConfigRevision,
		InitialConfigRef: data.Trace.InitialConfigRef,
		ActiveConfigRef:  data.Trace.ActiveConfigRef,
		Evidence:         data.Trace.Evidence,
		Tasks:            data.Trace.Tasks,
		Conditions:       data.Conditions,
		IncludeBees:      data.Include.Has(IncludeBees),
		IncludeColony:    data.Include.Has(IncludeColony),
		IncludeCues:      data.Include.Has(IncludeCues),
		IncludeArtifacts: data.Include.Has(IncludeArtifacts),
		IncludePatches:   data.Include.Has(IncludePatches),
		IncludeConfig:    data.Include.Has(IncludeConfig),
		IncludeSkills:    data.Include.Has(IncludeSkills),
		Skills:           data.Skills,
		Config:           data.Config,
		ConfigOmissions:  configOmissions(data.Config),
		ConfigOmitted:    configOmittedCount(data.Config),
		BeeYAML:          data.BeeYAML,
		ColonyYAML:       data.ColonyYAML,
		CueYAML:          data.CueYAML,
		Artifacts:        data.Artifacts,
		Patches:          data.Patches,
		PatchDiagnostics: data.PatchDiagnostics,
	}
	if data.Include.Has(IncludeUsage) {
		page.UsageAggregateLine = formatUsageAggregate(data.Trace.Usage)
	}
	for _, run := range data.Runs {
		view := htmlRunView{Run: run}
		if run.Model != "" {
			view.ModelLine = run.Model
			if run.Profile != "" {
				view.ModelLine += " · " + run.Profile
			}
		}
		if data.Include.Has(IncludeDurations) {
			view.DurationLine = formatWallDuration(run)
		}
		if data.Include.Has(IncludeUsage) {
			view.UsageLine = formatUsageTokens(run.Usage)
		}
		if data.Include.Has(IncludeAgentLogs) {
			view.IncludeAgentLog = true
			view.AgentLog = agentLogByAgentID(data.AgentLogs, run.AgentID)
		}
		if data.Include.HasConversation() {
			view.IncludeConversation = true
			view.Conversation = conversationView(conversationByAgentID(data.Conversations, run.AgentID))
		}
		page.Runs = append(page.Runs, view)
	}
	if data.Trace.EnergyBudget > 0 {
		page.HasEnergy = true
		page.EnergyBudget = data.Trace.EnergyBudget
		page.EnergyAdded = data.Trace.EnergyAdded
		page.HoneyPrimary = taskledger.FormatHoneyRemaining(
			data.Trace.EnergyRemaining, data.Trace.EnergyBudget, data.Trace.EnergyAdded)
		page.HoneySecondary = taskledger.FormatHoneySecondary(data.Trace.EnergyBudget, data.Trace.EnergyAdded)
		page.LowEnergy = data.Trace.LowEnergy
	}
	if data.Trace.Config != nil {
		page.HasConfig = true
		if data.Trace.Config.Pending != nil {
			page.PendingConfig = fmt.Sprintf("%s · source %s · expected revision %d",
				data.Trace.Config.Pending.ChangeID, data.Trace.Config.Pending.Source, data.Trace.Config.Pending.ExpectedRevision)
		}
	}
	if data.Trace.Lineage != nil {
		lineage := data.Trace.Lineage
		page.HasLineage = true
		page.ForkOf = lineage.SourceTrace
		page.ForkID = lineage.ForkID
		page.SourceTask = lineage.SourceTask
		page.SourceAttempt = lineage.SourceAttempt
		page.SourceConfigRef = lineage.SourceConfigRef
		page.SourceRevision = lineage.SourceConfigRevision
		page.SourceBaseSHA = lineage.SourceBaseSHA
		page.BaseSHA = lineage.BaseSHA
		page.DeltaForm = lineage.Delta.Form
		page.Branch = lineage.Branch
	}
	if data.Trace.Worktree != nil {
		page.HasWorktree = true
		page.WorktreePath = data.Trace.Worktree.Path
		page.WorktreeBranch = data.Trace.Worktree.Branch
		page.WorktreeBaseSHA = data.Trace.Worktree.BaseSHA
		page.WorktreeCreated = formatTime(data.Trace.Worktree.CreatedAt)
	}
	for _, item := range data.Events {
		page.Events = append(page.Events, htmlEventView{
			Type:        string(item.Type),
			PayloadKind: item.PayloadKind,
			CreatedAt:   formatTime(item.CreatedAt),
			Summary:     item.Summary,
			AgentID:     item.AgentID,
			Bee:         item.Bee,
			TaskID:      item.TaskID,
			Severity:    item.Severity,
			RawJSON:     template.HTML(rawEventJSON(item.Raw)), //nolint:gosec // escaped via json.Marshal
		})
	}

	funcs := template.FuncMap{
		"badgeClass":            badgeClass,
		"formatTime":            formatTime,
		"formatMarkdown":        formatMarkdown,
		"lower":                 strings.ToLower,
		"join":                  strings.Join,
		"patchPublicationLabel": patchPublicationLabel,
		"conditionBadgeClass":   conditionBadgeClass,
		"conditionFlags":        conditionFlags,
		"conditionPatternNote":  conditionPatternNote,
		"conditionReason":       conditionReason,
		"conditionReasonLabel":  conditionReasonLabel,
		"formatMilliseconds":    formatMilliseconds,
		"kindSuffix": func(kind string) string {
			if kind == "" {
				return ""
			}
			return " · " + kind
		},
	}
	tmpl, err := template.New("export").Funcs(funcs).Parse(exportHTMLTemplate)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, page); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func conversationView(conversation ConversationExport) htmlConversationView {
	view := htmlConversationView{Omitted: conversation.Omitted}
	for _, turn := range conversation.Turns {
		row := htmlDialogueTurn{Role: turn.Role}
		if !turn.Timestamp.IsZero() {
			row.HasTimestamp = true
			row.Timestamp = formatTime(turn.Timestamp)
		}
		for _, block := range turn.Blocks {
			switch block.Kind {
			case adapters.DialogueBlockTool:
				if block.Tool == nil {
					continue
				}
				row.Blocks = append(row.Blocks, htmlDialogueBlock{
					Kind:       string(adapters.DialogueBlockTool),
					ToolName:   block.Tool.Name,
					ToolStatus: block.Tool.Status,
				})
			case adapters.DialogueBlockReasoning:
				if block.Reasoning == "" {
					continue
				}
				row.Blocks = append(row.Blocks, htmlDialogueBlock{
					Kind:      string(adapters.DialogueBlockReasoning),
					Text:      formatMarkdown(block.Reasoning),
					Truncated: block.Truncated,
				})
			case adapters.DialogueBlockText:
				row.Blocks = append(row.Blocks, htmlDialogueBlock{
					Kind:      string(adapters.DialogueBlockText),
					Text:      formatMarkdown(block.Text),
					Truncated: block.Truncated,
				})
			}
		}
		if len(row.Blocks) == 0 {
			continue
		}
		view.Turns = append(view.Turns, row)
	}
	return view
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

func badgeClass(state string) string {
	s := strings.ToLower(strings.TrimSpace(state))
	switch s {
	case "active", "running", "queued", "ready", "in_progress":
		return "active"
	case "completed", "done":
		return "completed"
	case "failed", "cancelled", "stale", "stopping", "error":
		return "failed"
	default:
		return ""
	}
}

func rawEventJSON(ev any) string {
	b, err := json.MarshalIndent(ev, "", "  ")
	if err != nil {
		return fmt.Sprintf("%q", err.Error())
	}
	return string(b)
}

const exportHTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Paseka export 🐝 — {{ .TraceID }}</title>
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=JetBrains+Mono:ital,wght@0,400;0,700;1,400;1,700&display=swap" rel="stylesheet">
<style>
:root {
  --bg: #0f1117;
  --panel: #171a22;
  --border: #2a3040;
  --text: #e8ecf4;
  --muted: #8b95a8;
  --accent: #6ea8ff;
  --danger: #ff6b6b;
  --ok: #5fd38d;
  --warn: #f0c14b;
  --font: ui-sans-serif, system-ui, -apple-system, Segoe UI, sans-serif;
  --mono: 'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
* { box-sizing: border-box; }
body {
  margin: 0;
  font-family: var(--font);
  background: var(--bg);
  color: var(--text);
  line-height: 1.45;
}
header {
  padding: 1.25rem 1.5rem 0.75rem;
  border-bottom: 1px solid var(--border);
}
header h1 { margin: 0; font-size: 1.35rem; }
.subtitle { margin: 0.25rem 0 0; color: var(--muted); font-size: 0.95rem; }
.layout {
  display: grid;
  gap: 1rem;
  padding: 1rem 1.5rem 2rem;
  max-width: 1100px;
  margin: 0 auto;
}
.panel {
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 1rem 1.1rem 1.2rem;
}
.panel h2, .panel h3 { margin: 0 0 0.75rem; font-size: 1rem; }
.stat-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 0.75rem;
  margin-bottom: 1rem;
}
.stat-card {
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 0.65rem 0.75rem;
  background: #12151d;
}
.stat-label {
  display: block;
  font-size: 0.78rem;
  color: var(--muted);
  margin-bottom: 0.25rem;
}
.stat-value { font-size: 1rem; font-weight: 600; }
.stat-sub {
  display: block;
  font-size: 0.78rem;
  color: var(--muted);
  margin-top: 0.2rem;
}
.meta {
  display: grid;
  grid-template-columns: 8rem 1fr;
  gap: 0.35rem 0.75rem;
  margin: 0 0 1rem;
  font-size: 0.88rem;
}
.meta dt { color: var(--muted); margin: 0; }
.meta dd { margin: 0; font-family: var(--mono); word-break: break-all; }
.muted { color: var(--muted); }
.bee { font-weight: 600; color: var(--text); }
.badge {
  display: inline-block;
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  padding: 0.1rem 0.4rem;
  border-radius: 999px;
  border: 1px solid var(--border);
}
.badge.active { color: var(--ok); border-color: #2f6b4a; }
.badge.completed { color: var(--accent); }
.badge.failed, .badge.cancelled { color: var(--danger); }
.badge.ok { color: var(--ok); border-color: #2f6b4a; }
.badge.warn { color: var(--warn); border-color: #6b5a2f; }
.compact-list { list-style: none; margin: 0; padding: 0; }
.compact-item {
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 0.5rem 0.65rem;
  margin-bottom: 0.4rem;
  background: #12151d;
}
.compact-item .top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 0.5rem;
}
.compact-item .id {
  font-family: var(--mono);
  font-size: 0.78rem;
  color: var(--muted);
}
.agent-log {
  margin-top: 0.55rem;
  padding-top: 0.45rem;
  border-top: 1px solid var(--border);
}
.agent-log h3 {
  margin: 0 0 0.35rem;
  font-size: 0.82rem;
}
.agent-log table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.78rem;
  font-family: var(--mono);
}
.agent-log th, .agent-log td {
  text-align: left;
  padding: 0.2rem 0.4rem 0.2rem 0;
  vertical-align: top;
  word-break: break-word;
}
.agent-log th { color: var(--muted); font-weight: 600; }
.conversation {
  margin-top: 0.55rem;
  padding-top: 0.45rem;
  border-top: 1px solid var(--border);
}
.conversation h3 {
  margin: 0 0 0.45rem;
  font-size: 0.82rem;
}
.dialogue-turn {
  border-left: 2px solid var(--border);
  padding: 0 0 0 0.6rem;
  margin: 0 0 0.6rem;
}
.dialogue-turn:last-child { margin-bottom: 0; }
.dialogue-role {
  font-family: var(--mono);
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--muted);
  margin-bottom: 0.25rem;
}
.dialogue-role.user { color: var(--accent); }
.dialogue-role.assistant { color: var(--ok); }
.dialogue-text {
  font-size: 0.85rem;
  margin: 0.2rem 0;
}
.dialogue-reasoning {
  border-left: 2px solid var(--warn);
  padding-left: 0.5rem;
  margin: 0.25rem 0;
  font-size: 0.8rem;
  color: var(--muted);
}
.dialogue-reasoning-label {
  display: block;
  font-family: var(--mono);
  font-size: 0.68rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--warn);
  margin-bottom: 0.15rem;
}
.dialogue-tool {
  font-size: 0.78rem;
  margin: 0.2rem 0;
}
.dialogue-tool code { color: var(--text); }
.dialogue-truncated {
  margin: 0.15rem 0 0;
  font-size: 0.72rem;
  color: var(--warn);
}
.timeline-feed { list-style: none; margin: 0; padding: 0; }
.timeline-item {
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 0.65rem 0.75rem;
  margin-bottom: 0.5rem;
  background: #12151d;
}
.timeline-top {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.82rem;
}
.timeline-type { font-family: var(--mono); color: var(--accent); }
.timeline-summary { margin-top: 0.35rem; font-size: 0.9rem; }
.timeline-meta {
  margin-top: 0.25rem;
  font-size: 0.78rem;
  font-family: var(--mono);
}
.timeline-raw {
  margin: 0.5rem 0 0;
  padding: 0.5rem;
  background: #0c0e14;
  border: 1px solid var(--border);
  border-radius: 6px;
  font-family: var(--mono);
  font-size: 0.75rem;
  overflow: auto;
  max-height: 16rem;
  white-space: pre-wrap;
  word-break: break-word;
}
details summary {
  cursor: pointer;
  color: var(--accent);
  font-size: 0.78rem;
  margin-top: 0.35rem;
  user-select: none;
}
.formatted-text {
  line-height: 1.5;
  word-break: break-word;
}
.formatted-text > :first-child { margin-top: 0; }
.formatted-text > :last-child { margin-bottom: 0; }
.formatted-text p { margin: 0.35rem 0; }
.formatted-text ul, .formatted-text ol {
  margin: 0.35rem 0;
  padding-left: 1.35rem;
}
.formatted-text li { margin: 0.15rem 0; }
.formatted-text h1, .formatted-text h2, .formatted-text h3,
.formatted-text h4, .formatted-text h5, .formatted-text h6 {
  margin: 0.5rem 0 0.25rem;
  font-size: 1em;
  font-weight: 600;
}
.formatted-text h1 { font-size: 1.1em; }
.formatted-text h2 { font-size: 1.05em; }
.formatted-text blockquote {
  margin: 0.35rem 0;
  padding-left: 0.75rem;
  border-left: 3px solid var(--border);
  color: var(--muted);
}
.formatted-text pre {
  margin: 0.35rem 0;
  padding: 0.5rem;
  background: #0c0e14;
  border: 1px solid var(--border);
  border-radius: 6px;
  overflow: auto;
  font-family: var(--mono);
  font-size: 0.8rem;
  white-space: pre-wrap;
}
.formatted-text code {
  font-family: var(--mono);
  font-size: 0.85em;
  background: #0c0e14;
  padding: 0.1rem 0.25rem;
  border-radius: 4px;
}
.formatted-text pre code {
  padding: 0;
  background: transparent;
}
.formatted-text a { color: var(--accent); }
code { font-family: var(--mono); font-size: 0.85em; }
</style>
</head>
<body>
<header>
  <h1>Paseka export 🐝</h1>
  <p class="subtitle">Flight trail <span class="bee">{{ .TraceID }}</span> · project <span class="bee">{{ .Slug }}</span></p>
  <p class="subtitle">{{ .AdmissionLine }}</p>
  <p class="subtitle">Exported {{ .ExportedAt }}</p>
</header>
<main class="layout">
  <section class="panel">
    <h2>Overview</h2>
    <div class="stat-grid">
      <div class="stat-card">
        <span class="stat-label">Runs</span>
        <span class="stat-value">{{ .RunCount }}</span>
      </div>
      <div class="stat-card">
        <span class="stat-label">Tasks</span>
        <span class="stat-value">{{ .TaskCount }}</span>
      </div>
      {{ if .HasEnergy }}
      <div class="stat-card">
        <span class="stat-label">Honey reserve</span>
        <span class="stat-value">{{ .HoneyPrimary }}</span>
        {{ if .HoneySecondary }}<span class="stat-sub">{{ .HoneySecondary }}</span>{{ end }}
      </div>
      {{ end }}
      <div class="stat-card">
        <span class="stat-label">Last activity</span>
        <span class="stat-value" style="font-size:0.88rem">{{ .LastActivityAt }}</span>
      </div>
      {{ if .Bees }}
      <div class="stat-card">
        <span class="stat-label">Bees</span>
        <span class="stat-value" style="font-size:0.88rem">{{ .Bees }}</span>
      </div>
      {{ end }}
      {{ if .UsageAggregateLine }}
      <div class="stat-card">
        <span class="stat-label">Usage</span>
        <span class="stat-value" style="font-size:0.88rem">{{ .UsageAggregateLine }}</span>
      </div>
      {{ end }}
    </div>
    <dl class="meta">
      <dt>Colony root</dt><dd><code>{{ .ColonyRoot }}</code></dd>
      <dt>Admission</dt><dd>{{ if .AdmissionState }}{{ .AdmissionState }}{{ else }}—{{ end }}</dd>
      {{ if .HasConfig }}
      <dt>Configuration</dt><dd><code>{{ .ActiveConfigRef }}</code> · {{ .ConfigPolicy }} · revision {{ .ConfigRevision }}</dd>
      <dt>Initial ConfigRef</dt><dd><code>{{ .InitialConfigRef }}</code></dd>
      {{ if .PendingConfig }}<dt>Pending change</dt><dd>{{ .PendingConfig }}</dd>{{ end }}
      {{ else }}
      <dt>Configuration</dt><dd>Not captured (legacy trail); configuration evidence is unavailable</dd>
      {{ end }}
      {{ if .HasLineage }}
      <dt>Fork of</dt><dd><code>{{ .ForkOf }}</code></dd>
      <dt>Fork id</dt><dd><code>{{ .ForkID }}</code></dd>
      <dt>Source task</dt><dd><code>{{ .SourceTask }}</code>{{ if .SourceAttempt }} · attempt <code>{{ .SourceAttempt }}</code>{{ end }}</dd>
      <dt>Source ConfigRef</dt><dd><code>{{ .SourceConfigRef }}</code> · revision {{ .SourceRevision }}</dd>
      <dt>Base SHA</dt><dd><code>{{ .BaseSHA }}</code></dd>
      {{ if .SourceBaseSHA }}<dt>Source base SHA</dt><dd><code>{{ .SourceBaseSHA }}</code></dd>{{ end }}
      <dt>Delta</dt><dd>{{ .DeltaForm }}</dd>
      {{ if .Branch }}<dt>Branch</dt><dd><code>{{ .Branch }}</code></dd>{{ end }}
      {{ end }}
      {{ if .HasWorktree }}
      <dt>Worktree</dt><dd><code>{{ .WorktreePath }}</code></dd>
      <dt>Branch</dt><dd>{{ if .WorktreeBranch }}{{ .WorktreeBranch }}{{ else }}—{{ end }}</dd>
      <dt>Base SHA</dt><dd><code>{{ if .WorktreeBaseSHA }}{{ .WorktreeBaseSHA }}{{ else }}—{{ end }}</code></dd>
      <dt>Worktree created</dt><dd>{{ .WorktreeCreated }}</dd>
      {{ end }}
    </dl>
    {{ if .Evidence }}
    <div class="muted" style="margin-top:1.25rem">
      <h3 style="font-size:1rem">Missing evidence</h3>
      <ul class="compact-list">
        {{ range .Evidence }}<li>{{ . }}</li>{{ end }}
      </ul>
    </div>
    {{ end }}
  </section>

  <section class="panel">
    <h2>Tasks</h2>
    {{ if .Tasks }}
    <ul class="compact-list">
      {{ range .Tasks }}
      <li class="compact-item">
        <div class="top">
          <span class="bee">{{ if .Title }}{{ .Title }}{{ else }}{{ .TaskID }}{{ end }}</span>
          <span class="badge {{ badgeClass .Status }}">{{ .Status }}</span>
        </div>
        <div class="id">{{ .TaskID }}{{ if .Bee }} · {{ .Bee }}{{ end }}{{ if .Pending }} · pending dispatch{{ end }}</div>
      </li>
      {{ end }}
    </ul>
    {{ else }}
    <p class="muted">No tasks in this trace.</p>
    {{ end }}
  </section>

  <section class="panel">
    <h2>Condition decisions</h2>
    {{ if .Conditions.Decisions }}
    <p class="muted">coverage {{ .Conditions.Coverage }} · {{ .Conditions.Summary.Total }} decision(s) · run {{ .Conditions.Summary.Run }} · skip {{ .Conditions.Summary.Skip }} · error {{ .Conditions.Summary.Error }}{{ if .Conditions.Summary.Other }} · other {{ .Conditions.Summary.Other }}{{ end }} · total {{ formatMilliseconds .Conditions.Summary.DurationMs }} · average {{ printf "%.1f" .Conditions.Summary.AverageDurationMs }}ms · max {{ formatMilliseconds .Conditions.Summary.MaxDurationMs }}</p>
    {{ if .Conditions.Summary.Pattern }}<p class="muted">pattern {{ .Conditions.Summary.Pattern }} — {{ conditionPatternNote .Conditions.Summary.Pattern }}</p>{{ end }}
    <ul class="compact-list">
      {{ range .Conditions.Decisions }}
      <li class="compact-item">
        <div class="top">
          <span class="bee">{{ if .Bee }}{{ .Bee }}{{ else }}—{{ end }}</span>
          <span class="badge {{ conditionBadgeClass .Verdict }}">{{ .Verdict }}</span>
        </div>
        <div class="id">{{ if .EventType }}{{ .EventType }}{{ else }}—{{ end }}{{ kindSuffix .EventKind }} · rule {{ .RuleIndex }}{{ if .EventID }} · event {{ .EventID }}{{ end }}{{ if .EventAgentID }} · agent {{ .EventAgentID }}{{ end }}</div>
        <div class="muted" style="font-size:0.78rem;margin-top:0.15rem">exit {{ .ExitCode }} · duration {{ formatMilliseconds .DurationMs }}{{ if .TimeoutMs }} · timeout {{ formatMilliseconds .TimeoutMs }}{{ end }} · workspace {{ if .Workspace }}{{ .Workspace }}{{ else }}—{{ end }}{{ if .OnError }} · on_error {{ .OnError }}{{ end }}</div>
        {{ if conditionFlags . }}<div class="muted" style="font-size:0.78rem;margin-top:0.15rem">flags {{ conditionFlags . }}</div>{{ end }}
        {{ if .Command }}<div class="id">command {{ join .Command " " }}{{ if .CommandHash }} · hash {{ .CommandHash }}{{ end }}</div>{{ else if .CommandHash }}<div class="id">hash {{ .CommandHash }}</div>{{ end }}
        <div class="id">config {{ if .ConfigRef }}{{ .ConfigRef }}{{ else }}—{{ end }} · revision {{ .ConfigRevision }}</div>
        {{ if .Error }}<div class="muted" style="font-size:0.78rem;margin-top:0.15rem">execution error: {{ .Error }}</div>{{ end }}
        {{ if conditionReason . }}<div class="muted" style="font-size:0.78rem;margin-top:0.35rem">{{ conditionReasonLabel . }}</div><pre class="timeline-raw">{{ conditionReason . }}</pre>{{ end }}
      </li>
      {{ end }}
    </ul>
    {{ else }}
    <p class="muted">No condition decisions recorded for this trail.</p>
    {{ end }}
    {{ if .Conditions.Warnings }}
    <h3>Condition diagnostics</h3>
    <ul>
      {{ range .Conditions.Warnings }}<li>[{{ .Group }}/{{ .Kind }}] {{ .Detail }}</li>{{ end }}
    </ul>
    {{ end }}
  </section>

  <section class="panel">
    <h2>Runs <span class="muted" style="font-weight:400;font-size:0.85rem">(oldest first)</span></h2>
    {{ if .Runs }}
    <ul class="compact-list">
      {{ range .Runs }}
      <li class="compact-item">
        <div class="top">
          <span class="bee">{{ if .Run.Bee }}{{ .Run.Bee }}{{ else }}{{ .Run.AgentID }}{{ end }}</span>
          <span class="badge {{ badgeClass .Run.State }}">{{ .Run.State }}</span>
        </div>
        <div class="id">{{ .Run.AgentID }}{{ if .Run.TaskID }} · {{ .Run.TaskID }}{{ end }}</div>
        {{ if .ModelLine }}<div class="id">{{ .ModelLine }}</div>{{ end }}
        <div class="muted" style="font-size:0.78rem;margin-top:0.2rem">{{ formatTime .Run.StartedAt }}{{ if .Run.FinishedAt }} → {{ formatTime .Run.FinishedAt }}{{ end }}</div>
        {{ if .DurationLine }}<div class="muted" style="font-size:0.78rem;margin-top:0.15rem">Duration: {{ .DurationLine }}</div>{{ end }}
        {{ if .UsageLine }}<div class="muted" style="font-size:0.78rem;margin-top:0.15rem">Usage: {{ .UsageLine }}</div>{{ end }}
        {{ if .Run.Summary }}<div class="formatted-text" style="font-size:0.85rem;margin-top:0.25rem">{{ formatMarkdown .Run.Summary }}</div>{{ end }}
        {{ if .IncludeAgentLog }}
        <div class="agent-log">
          <h3>Agent log</h3>
          {{ if .AgentLog.Omitted }}
          <p class="muted" style="margin:0;font-size:0.78rem">omitted: {{ .AgentLog.Omitted }}</p>
          {{ else if .AgentLog.ToolCalls }}
          <table>
            <thead><tr><th>Name</th><th>Args</th><th>Call id</th></tr></thead>
            <tbody>
            {{ range .AgentLog.ToolCalls }}
            <tr><td>{{ .Name }}</td><td>{{ .Args }}</td><td>{{ .CallID }}</td></tr>
            {{ end }}
            </tbody>
          </table>
          {{ if .AgentLog.Truncated }}<p class="muted" style="margin:0.35rem 0 0;font-size:0.75rem">Showing first 100 tool calls.</p>{{ end }}
          {{ else }}
          <p class="muted" style="margin:0;font-size:0.78rem">No tool calls.</p>
          {{ end }}
        </div>
        {{ end }}
        {{ if .IncludeConversation }}
        <div class="conversation">
          <h3>Conversation</h3>
          {{ if .Conversation.Omitted }}
          <p class="muted" style="margin:0;font-size:0.78rem">omitted: {{ .Conversation.Omitted }}</p>
          {{ else if .Conversation.Turns }}
          {{ range .Conversation.Turns }}
          <div class="dialogue-turn">
            <div class="dialogue-role {{ .Role }}">{{ .Role }}{{ if .HasTimestamp }} · {{ .Timestamp }}{{ end }}</div>
            {{ range .Blocks }}
            {{ if eq .Kind "tool" }}
            <div class="dialogue-tool"><code>{{ .ToolName }}</code> · <span class="badge {{ badgeClass .ToolStatus }}">{{ .ToolStatus }}</span></div>
            {{ else if eq .Kind "reasoning" }}
            <div class="dialogue-reasoning">
              <span class="dialogue-reasoning-label">reasoning</span>
              <div class="formatted-text">{{ .Text }}</div>
            </div>
            {{ if .Truncated }}<p class="dialogue-truncated">truncated</p>{{ end }}
            {{ else }}
            <div class="dialogue-text formatted-text">{{ .Text }}</div>
            {{ if .Truncated }}<p class="dialogue-truncated">truncated</p>{{ end }}
            {{ end }}
            {{ end }}
          </div>
          {{ end }}
          {{ else }}
          <p class="muted" style="margin:0;font-size:0.78rem">No conversation turns.</p>
          {{ end }}
        </div>
        {{ end }}
      </li>
      {{ end }}
    </ul>
    {{ else }}
    <p class="muted">No runs in this trace.</p>
    {{ end }}
  </section>

  {{ if .IncludeSkills }}
  <section class="panel">
    <h2>Skills offered</h2>
    {{ if .Skills }}
    {{ range .Skills }}
    <h3>{{ if .Bee }}{{ .Bee }}{{ else }}{{ .AgentID }}{{ end }} · <code>{{ .AgentID }}</code></h3>
    {{ if .ConfigRef }}<p class="muted">Pinned configuration <code>{{ .ConfigRef }}</code></p>{{ end }}
    {{ if .Omitted }}
    <p class="muted">offered skills unavailable: {{ .Omitted }}</p>
    {{ else if .None }}
    <p class="muted">none — the run's pinned configuration offered no skills.</p>
    {{ else }}
    <ul>
      {{ range .Offered }}
      <li><strong>{{ .Name }}</strong>{{ if .Description }} — {{ .Description }}{{ end }}{{ if .Path }}<div class="id"><code>{{ .Path }}</code></div>{{ end }}</li>
      {{ end }}
    </ul>
    {{ end }}
    {{ end }}
    {{ else }}
    <p class="muted">No runs in this trace.</p>
    {{ end }}
  </section>

  <section class="panel">
    <h2>Skills used</h2>
    {{ if .Skills }}
    {{ range .Skills }}
    <h3>{{ if .Bee }}{{ .Bee }}{{ else }}{{ .AgentID }}{{ end }} · <code>{{ .AgentID }}</code></h3>
    {{ if .Note }}<p class="muted">{{ .Note }}</p>{{ end }}
    {{ if .UsedOmitted }}
    <p class="muted">used skills unavailable: {{ .UsedOmitted }}</p>
    {{ else if .UsedNone }}
    <p class="muted">none — the run's transcript and load records reference no skills.</p>
    {{ else }}
    <ul>
      {{ range .Used }}
      <li><strong>{{ .Name }}</strong>
        {{ if .Evidence }}<div class="id">{{ range .Evidence }}<div>{{ . }}</div>{{ end }}</div>{{ end }}
        {{ if .Omitted }}<div class="muted">body omitted: {{ .Omitted }}</div>{{ else }}<pre>{{ .Body }}</pre>{{ end }}
      </li>
      {{ end }}
    </ul>
    {{ end }}
    {{ end }}
    {{ else }}
    <p class="muted">No runs in this trace.</p>
    {{ end }}
  </section>
  {{ end }}

  <section class="panel">
    <h2>Timeline <span class="muted" style="font-weight:400;font-size:0.85rem">({{ len .Events }} events, oldest first)</span></h2>
    {{ if .Events }}
    <ul class="timeline-feed">
      {{ range .Events }}
      <li class="timeline-item">
        <div class="timeline-top">
          <span class="timeline-type">{{ .Type }}{{ kindSuffix .PayloadKind }}</span>
          <span class="muted">{{ .CreatedAt }}</span>
        </div>
        <div class="timeline-summary formatted-text">{{ formatMarkdown .Summary }}</div>
        <div class="timeline-meta muted">{{ .AgentID }}{{ if .Bee }} · {{ .Bee }}{{ end }}{{ if .TaskID }} · task {{ .TaskID }}{{ end }}{{ if .Severity }} · {{ .Severity }}{{ end }}</div>
        <details>
          <summary>Show raw JSON</summary>
          <pre class="timeline-raw">{{ .RawJSON }}</pre>
        </details>
      </li>
      {{ end }}
    </ul>
    {{ else }}
    <p class="muted">No events in this trace.</p>
    {{ end }}
  </section>

  {{ if .IncludeBees }}
  <section class="panel">
    <h2>Bees</h2>
    {{ if .BeeYAML }}
    {{ range .BeeYAML }}
    <h3>{{ .Name }}</h3>
    <p class="muted"><code>{{ .Path }}</code></p>
    <pre class="timeline-raw">{{ .Content }}</pre>
    {{ end }}
    {{ else }}
    <p class="muted">No bee YAML found.</p>
    {{ end }}
  </section>
  {{ end }}

  {{ if .IncludeColony }}
  <section class="panel">
    <h2>Colony</h2>
    {{ if .ColonyYAML }}
    <p class="muted"><code>{{ .ColonyYAML.Path }}</code></p>
    {{ if .ColonyYAML.Missing }}
    <p class="muted">No colony.yaml found.</p>
    {{ else }}
    <pre class="timeline-raw">{{ .ColonyYAML.Content }}</pre>
    {{ end }}
    {{ end }}
  </section>
  {{ end }}

  {{ if .IncludeCues }}
  <section class="panel">
    <h2>Cues</h2>
    {{ if .CueYAML }}
    {{ range .CueYAML }}
    <h3>{{ .Name }}</h3>
    <p class="muted"><code>{{ .Path }}</code></p>
    <pre class="timeline-raw">{{ .Content }}</pre>
    {{ end }}
    {{ else }}
    <p class="muted">No cues found.</p>
    {{ end }}
  </section>
  {{ end }}

  {{ if .IncludeArtifacts }}
  <section class="panel">
    <h2>Trail artifacts</h2>
    {{ if .Artifacts }}
    {{ range .Artifacts }}
    <h3>{{ if .Title }}{{ .Title }}{{ else }}{{ .ArtifactKind }}{{ end }}</h3>
    <p class="muted"><code>{{ .Ref }}</code></p>
    {{ if .Omitted }}
    <p class="muted">{{ .Omitted }}</p>
    {{ else if .IsMarkdown }}
    <div class="formatted-text">{{ formatMarkdown .Content }}</div>
    {{ else }}
    <pre class="timeline-raw">{{ .Content }}</pre>
    {{ end }}
    {{ end }}
    {{ else }}
    <p class="muted">No trail artifacts in the comb.</p>
    {{ end }}
  </section>
  {{ end }}

  {{ if .IncludeConfig }}
  <section class="panel">
    <h2>Configuration</h2>
    {{ if not .Config }}
    <p class="muted">Configuration evidence was not requested.</p>
    {{ else if .Config.Missing }}
    <p class="muted">{{ .Config.Missing }}</p>
    {{ else }}
    <p class="muted">policy {{ .Config.Policy }} · revision {{ .Config.Revision }} · initial <code>{{ .Config.InitialConfigRef }}</code> · active <code>{{ .Config.ActiveConfigRef }}</code></p>
    {{ if gt .ConfigOmitted 0 }}<p class="muted">{{ .ConfigOmitted }} retained file(s) omitted from this export; the reasons are listed below.</p>{{ end }}
    {{ range .Config.Snapshots }}
    <h3><code>{{ .ConfigRef }}</code>{{ if .Roles }} · {{ join .Roles ", " }}{{ end }}</h3>
    {{ if .Missing }}
    <p class="muted">unavailable: {{ .Missing }}</p>
    {{ else }}
    <p class="muted">{{ .FileCount }} file(s){{ if .Omitted }} · {{ .Omitted }} omitted{{ end }}</p>
    {{ range .Files }}
    <h4><code>{{ .Path }}</code></h4>
    <p class="muted">{{ .Bytes }} bytes · mode {{ .Mode }}{{ if .Private }} · private{{ end }}</p>
    {{ if .Omitted }}
    <p class="muted">omitted: {{ .Omitted }}</p>
    {{ else }}
    <pre class="timeline-raw">{{ .Content }}</pre>
    {{ end }}
    {{ end }}
    {{ end }}
    {{ end }}
    {{ if .ConfigOmissions }}
    <h3>Export omissions</h3>
    <ul>
    {{ range .ConfigOmissions }}<li>{{ . }}</li>{{ end }}
    </ul>
    {{ end }}
    {{ end }}
  </section>
  {{ end }}

  {{ if .IncludePatches }}
  <section class="panel">
    <h2>Proposal patches</h2>
    <p class="muted">Archive of what the diff collector returned when each run finished.
      Not a strict per-run delta, not a workspace backup, and not proof of the code a Guard approved.</p>
    {{ if .Patches }}
    {{ range .Patches }}
    <h3>{{ .AgentID }} · {{ patchPublicationLabel .Publication }}</h3>
    <p class="muted"><code>{{ .Ref }}</code></p>
    <p class="muted">{{ .Bee }} · {{ .Mode }} · {{ .Kind }} · workspace {{ .Workspace }} · {{ .Bytes }} bytes{{ if .FileCount }}, {{ .FileCount }} file(s){{ end }} · captured {{ formatTime .CapturedAt }}</p>
    {{ if or .TaskID .BaseSha .WorktreePath }}<p class="muted">{{ if .TaskID }}task <code>{{ .TaskID }}</code>{{ end }}{{ if .BaseSha }}{{ if .TaskID }} · {{ end }}base <code>{{ .BaseSha }}</code>{{ end }}{{ if .WorktreePath }}{{ if or .TaskID .BaseSha }} · {{ end }}worktree <code>{{ .WorktreePath }}</code>{{ end }}</p>{{ end }}
    {{ if .Summary }}<p>{{ .Summary }}</p>{{ end }}
    {{ if .PublishError }}<p class="muted">last publish error: {{ .PublishError }}</p>{{ end }}
    {{ if .Omitted }}
    <p class="muted">{{ .Omitted }}</p>
    {{ else }}
    <pre class="timeline-raw">{{ .Content }}</pre>
    {{ end }}
    {{ end }}
    {{ else }}
    <p class="muted">No proposal patches archived for this trail.</p>
    {{ end }}
    {{ if .PatchDiagnostics }}
    <h3>Incomplete patch records</h3>
    <ul>
    {{ range .PatchDiagnostics }}
      <li><code>{{ .AgentID }}</code>: {{ .Reason }}</li>
    {{ end }}
    </ul>
    {{ end }}
  </section>
  {{ end }}
</main>
</body>
</html>`
