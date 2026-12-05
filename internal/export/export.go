package export

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/hiveview"
	"github.com/russ-p/paseka/internal/runs"

	"github.com/russ-p/paseka/internal/artifacts"
)

// Options configures a trace export.
type Options struct {
	TraceID   string
	OutputDir string
	Format    Format
	Include   IncludeSet
	// Transcripts overrides the default Cursor/Pi transcript lookup.
	Transcripts TranscriptLookup
	// TranscriptTimeout bounds each provider resolution; zero means the
	// package default.
	TranscriptTimeout time.Duration
}

// TraceExportData is the view model passed to export renderers.
type TraceExportData struct {
	Slug          string
	ColonyRoot    string
	ExportedAt    time.Time
	Trace         hiveview.TraceDetailView
	Runs          []hiveview.RunView
	Events        []hiveview.EventFeedItem
	Include       IncludeSet
	BeeYAML       []NamedYAML
	ColonyYAML    *NamedYAML
	CueYAML       []NamedYAML
	Artifacts     []ArtifactExport
	AgentLogs     []AgentLogExport
	Conversations []ConversationExport
	Patches       []PatchExport
	// PatchDiagnostics explain records on disk that are not ordinary entries, so one
	// malformed file cannot make the valid ones disappear.
	PatchDiagnostics []PatchDiagnosticExport
	// Config carries the trail's retained configuration evidence. Private inputs
	// are listed with their omission reason instead of their contents.
	Config *ConfigExport
	// Skills carries, per run, the set that run was offered, resolved from the
	// run's own pinned configuration snapshot.
	Skills []RunSkillsExport
	// Conditions is the same read-only subscription-condition decision projection
	// `paseka inspect conditions` and the Console serve. An export carries it so an
	// audit does not depend on the machine that made the decisions.
	Conditions runs.ConditionDecisions
}

// ArtifactExport is one inlined comb file for trace export.
type ArtifactExport struct {
	Ref          string
	ArtifactKind string
	Title        string
	Content      string
	Omitted      string
	IsMarkdown   bool
}

// RenderTrace builds a self-contained trace report for one flight trail and
// returns its bytes. It is the render half of ExportTrace, split out so a caller
// that answers an HTTP request can stream the report without a temp file.
func RenderTrace(ctx colony.Context, opts Options) ([]byte, error) {
	traceID := strings.TrimSpace(opts.TraceID)
	if traceID == "" {
		return nil, fmt.Errorf("trace id is required")
	}

	detail, ok, err := hiveview.GetTrace(ctx, traceID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("trace %q not found", traceID)
	}

	events, err := runs.ReadTraceEvents(ctx.ColonyRoot, traceID)
	if err != nil {
		return nil, err
	}
	feedItems := hiveview.BuildEventFeedItems(ctx.ColonyRoot, traceID, events)

	runsView := append([]hiveview.RunView(nil), detail.Runs...)
	hiveview.SortRunsAsc(runsView)

	format := opts.Format
	if format == "" {
		format = FormatHTML
	}

	data, err := buildTraceExportData(ctx, detail, runsView, feedItems, opts)
	if err != nil {
		return nil, err
	}

	switch format {
	case FormatHTML:
		return RenderHTML(data)
	case FormatMarkdown:
		return RenderMarkdown(data)
	default:
		return nil, fmt.Errorf("unsupported export format %q", format)
	}
}

// ExportTrace writes a self-contained trace report for one flight trail.
func ExportTrace(ctx colony.Context, opts Options) (string, error) {
	traceID := strings.TrimSpace(opts.TraceID)
	if traceID == "" {
		return "", fmt.Errorf("trace id is required")
	}

	format := opts.Format
	if format == "" {
		format = FormatHTML
	}

	content, err := RenderTrace(ctx, opts)
	if err != nil {
		return "", err
	}

	outDir := opts.OutputDir
	if outDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		outDir = wd
	}

	filename := OutputFilename(ctx.Slug, traceID, format)
	outPath := filepath.Join(outDir, filename)

	if err := os.WriteFile(outPath, content, 0o644); err != nil {
		return "", err
	}

	abs, err := filepath.Abs(outPath)
	if err != nil {
		return outPath, nil
	}
	return abs, nil
}

// OutputFilename returns the default export filename for a slug, trace id, and format.
func OutputFilename(slug, traceID string, format Format) string {
	ext := "html"
	if format == FormatMarkdown {
		ext = "md"
	}
	return fmt.Sprintf("paseka-export-%s-%s.%s", sanitizeFilename(slug), sanitizeFilename(traceID), ext)
}

func buildTraceExportData(ctx colony.Context, detail hiveview.TraceDetailView, runsView []hiveview.RunView, feedItems []hiveview.EventFeedItem, opts Options) (TraceExportData, error) {
	include := opts.Include
	data := TraceExportData{
		Slug:       ctx.Slug,
		ColonyRoot: ctx.ColonyRoot,
		ExportedAt: time.Now().UTC(),
		Trace:      detail,
		Runs:       runsView,
		Events:     feedItems,
		Include:    include,
	}
	conditions, err := runs.BuildConditionDecisions(ctx.ColonyRoot, detail.TraceID, time.Now().UTC())
	if err != nil {
		return TraceExportData{}, err
	}
	data.Conditions = conditions
	if include.Has(IncludeAgentLogs) {
		data.AgentLogs = resolveAgentLogs(runsView, opts.Transcripts, opts.TranscriptTimeout)
	}
	if include.HasConversation() {
		data.Conversations = resolveConversations(runsView, opts.Transcripts, opts.TranscriptTimeout, include.HasReasoning())
	}
	if include.Has(IncludeBees) {
		bees, err := loadBeeYAML(ctx.ColonyRoot, detail.Bees)
		if err != nil {
			return TraceExportData{}, err
		}
		data.BeeYAML = bees
	}
	if include.Has(IncludeColony) {
		colonyYAML, err := loadColonyYAML(ctx.ColonyRoot)
		if err != nil {
			return TraceExportData{}, err
		}
		data.ColonyYAML = colonyYAML
	}
	if include.Has(IncludeCues) {
		cueYAML, err := loadCueYAML(ctx.ColonyRoot)
		if err != nil {
			return TraceExportData{}, err
		}
		data.CueYAML = cueYAML
	}
	if include.Has(IncludeArtifacts) {
		artifactExports, err := loadArtifactExports(ctx.ColonyRoot, detail.TraceID)
		if err != nil {
			return TraceExportData{}, err
		}
		data.Artifacts = artifactExports
	}
	if include.Has(IncludeConfig) {
		configExport, err := loadConfigExport(ctx.ColonyRoot, detail.TraceID)
		if err != nil {
			return TraceExportData{}, err
		}
		data.Config = configExport
	}
	if include.Has(IncludeSkills) {
		data.Skills = loadSkillsExport(ctx, detail.TraceID, runsView, opts.Transcripts, opts.TranscriptTimeout)
	}
	if include.Has(IncludePatches) {
		patchExports, patchDiagnostics, err := loadPatchExports(ctx.ColonyRoot, detail.TraceID)
		if err != nil {
			return TraceExportData{}, err
		}
		data.Patches = patchExports
		data.PatchDiagnostics = patchDiagnostics
	}
	return data, nil
}

func loadArtifactExports(colonyRoot, traceID string) ([]ArtifactExport, error) {
	items, err := artifacts.ListItems(colonyRoot, traceID)
	if err != nil {
		return nil, err
	}
	out := make([]ArtifactExport, 0, len(items))
	for _, item := range items {
		entry := ArtifactExport{
			Ref:          item.Ref,
			ArtifactKind: item.ArtifactKind,
			Title:        item.Title,
			IsMarkdown:   strings.HasSuffix(strings.ToLower(item.Ref), ".md"),
		}
		data, err := artifacts.ReadContent(colonyRoot, traceID, item.Ref)
		if err != nil {
			entry.Omitted = err.Error()
		} else if !artifacts.IsTextContent(data) {
			entry.Omitted = "binary or invalid UTF-8"
		} else if len(data) > artifacts.MaxInlineExportBytes {
			entry.Omitted = "file too large for inline export"
		} else {
			entry.Content = string(data)
		}
		out = append(out, entry)
	}
	return out, nil
}

func sanitizeFilename(s string) string {
	replacer := strings.NewReplacer(
		"/", "-",
		"\\", "-",
		":", "-",
		"*", "-",
		"?", "-",
		"\"", "-",
		"<", "-",
		">", "-",
		"|", "-",
		" ", "-",
	)
	return replacer.Replace(strings.TrimSpace(s))
}
