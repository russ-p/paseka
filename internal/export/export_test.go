package export

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/adapters"
	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/hiveview"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/skills"
	"github.com/russ-p/paseka/internal/trailconfig"
)

func setupExportColony(t *testing.T) (colony.Context, string) {
	t.Helper()
	repo := t.TempDir()
	slug := "export-test"
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	homeDir := filepath.Join(home, "paseka", slug)
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, "config.yaml"), []byte("colony_root: "+repo+"\nslug: "+slug+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, "state.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return colony.Context{ColonyRoot: repo, Slug: slug}, repo
}

func writeCompletedRun(t *testing.T, repo, traceID string, started time.Time, usage *protocol.Usage) {
	t.Helper()
	writeCompletedRunCfg(t, repo, traceID, started, completedRunCfg{Usage: usage})
}

type completedRunCfg struct {
	AgentID           string
	Bee               string
	Adapter           string
	ProviderSessionID string
	State             protocol.RunStatus
	Usage             *protocol.Usage
	ConfigRef         string
	ConfigRevision    int
	Skills            []string
}

func writeCompletedRunCfg(t *testing.T, repo, traceID string, started time.Time, cfg completedRunCfg) {
	t.Helper()
	agentID := cfg.AgentID
	if agentID == "" {
		agentID = "agent-1"
	}
	adapter := cfg.Adapter
	if adapter == "" {
		adapter = "cursor"
	}
	state := cfg.State
	if state == "" {
		state = protocol.StatusCompleted
	}
	bee := cfg.Bee
	if bee == "" {
		bee = "scout"
	}
	d := runs.Dir{ColonyRoot: repo, TraceID: traceID, AgentID: agentID}
	if err := d.Prepare(); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteRequest(protocol.Request{
		ProtocolVersion: protocol.Version,
		TraceID:         traceID,
		AgentID:         agentID,
		Bee:             bee,
		Adapter:         adapter,
		Workspace:       repo,
		ColonyRoot:      repo,
		ConfigRef:       cfg.ConfigRef,
		ConfigRevision:  cfg.ConfigRevision,
		Skills:          cfg.Skills,
		CreatedAt:       started,
	}); err != nil {
		t.Fatal(err)
	}
	finished := started.Add(90 * time.Second)
	if err := d.WriteStatusSnapshot(protocol.StatusSnapshot{
		ProtocolVersion: protocol.Version,
		State:           state,
		StartedAt:       started,
		FinishedAt:      finished,
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteResult(protocol.Result{
		ProtocolVersion:   protocol.Version,
		TraceID:           traceID,
		AgentID:           agentID,
		Status:            state,
		Summary:           "done",
		Usage:             cfg.Usage,
		ProviderSessionID: cfg.ProviderSessionID,
		FinishedAt:        finished,
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.AppendEvent(protocol.Event{
		ProtocolVersion: protocol.Version,
		TraceID:         traceID,
		AgentID:         agentID,
		Seq:             1,
		Type:            protocol.EventInsight,
		CreatedAt:       started.Add(2 * time.Second),
		Payload:         []byte(`{"kind":"narrative","text":"hello export"}`),
	}); err != nil {
		t.Fatal(err)
	}
}

// writeSkillsExportColony writes a colony with one roles' skill gate and the
// matching store entries. It is the fixture the export resolves from each run's
// pinned snapshot.
func writeSkillsExportColony(t *testing.T, repo string, refs []string, skills map[string]string) {
	t.Helper()
	files := map[string]string{
		".paseka/colony.yaml":        "slug: export-test\n",
		".paseka/prompts/scout.md":   "scout instructions\n",
		".paseka/prompts/noskill.md": "no-skill instructions\n",
		".paseka/bees/noskill.yaml":  "role: noskill\nadapter: script\nprompt_template: noskill.md\ncommand:\n  - echo\n",
	}
	bee := "role: scout\nadapter: script\nprompt_template: scout.md\ncommand:\n  - echo\n"
	if len(refs) > 0 {
		bee += "skills:\n"
		for _, ref := range refs {
			bee += "  - " + ref + "\n"
		}
	}
	files[".paseka/bees/scout.yaml"] = bee
	for name, description := range skills {
		files[".paseka/skills/"+name+"/SKILL.md"] = "---\nname: " + name +
			"\ndescription: " + description + "\n---\n\n" + name + " body\n"
	}
	for rel, content := range files {
		path := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func removeSkillExportEntry(t *testing.T, repo, name string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(repo, ".paseka", "skills", name)); err != nil {
		t.Fatal(err)
	}
}

func TestExportSkillsOfferedNoneAndUnreadableSnapshot(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-skills"
	writeSkillsExportColony(t, repo, []string{"alpha"}, map[string]string{
		"alpha": "Alpha procedure.",
	})
	manifest, err := trailconfig.Ensure(ctx, traceID)
	if err != nil {
		t.Fatal(err)
	}

	started := time.Now().UTC().Add(-3 * time.Minute)
	writeCompletedRunCfg(t, repo, traceID, started, completedRunCfg{
		AgentID: "agent-offered", ConfigRef: manifest.InitialConfigRef, ConfigRevision: manifest.ConfigRevision,
	})
	writeCompletedRunCfg(t, repo, traceID, started.Add(time.Minute), completedRunCfg{
		AgentID: "agent-none", Bee: "noskill", ConfigRef: manifest.InitialConfigRef, ConfigRevision: manifest.ConfigRevision,
	})
	writeCompletedRunCfg(t, repo, traceID, started.Add(2*time.Minute), completedRunCfg{
		AgentID: "agent-missing", ConfigRef: "sha256:" + strings.Repeat("0", 64), ConfigRevision: 9,
	})

	include := mustInclude(t, "skills")
	md, err := ExportTrace(ctx, Options{TraceID: traceID, OutputDir: t.TempDir(), Format: FormatMarkdown, Include: include})
	if err != nil {
		t.Fatal(err)
	}
	mdBody, err := os.ReadFile(md)
	if err != nil {
		t.Fatal(err)
	}
	text := string(mdBody)
	for _, want := range []string{
		"## Skills offered",
		"agent-offered",
		"**alpha**",
		"Alpha procedure.",
		filepath.Join("skills", "alpha", "SKILL.md"),
		"none — the run's pinned configuration offered no skills.",
		"offered skills unavailable:",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("markdown skills export missing %q:\n%s", want, text)
		}
	}
	if got := strings.Count(text, "none — the run's pinned configuration offered no skills."); got != 1 {
		t.Fatalf("explicit none appears %d times, want once:\n%s", got, text)
	}

	htmlPath, err := ExportTrace(ctx, Options{TraceID: traceID, OutputDir: t.TempDir(), Format: FormatHTML, Include: include})
	if err != nil {
		t.Fatal(err)
	}
	htmlBody, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	htmlText := string(htmlBody)
	for _, want := range []string{
		"<h2>Skills offered</h2>",
		"agent-offered",
		"<strong>alpha</strong>",
		"Alpha procedure.",
		filepath.Join("skills", "alpha", "SKILL.md"),
		"none — the run's pinned configuration offered no skills.",
		"offered skills unavailable:",
	} {
		if !strings.Contains(htmlText, want) {
			t.Fatalf("html skills export missing %q:\n%s", want, htmlText)
		}
	}

	// The default report stays free of the section and its resolver work.
	plain, err := ExportTrace(ctx, Options{TraceID: traceID, OutputDir: t.TempDir(), Format: FormatMarkdown})
	if err != nil {
		t.Fatal(err)
	}
	plainBody, err := os.ReadFile(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plainBody), "## Skills offered") {
		t.Fatalf("default export carried the skills section:\n%s", plainBody)
	}
}

func TestExportSkillsOfferedCorruptSnapshotOmission(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-skills-corrupt"
	writeSkillsExportColony(t, repo, []string{"alpha"}, map[string]string{
		"alpha": "Alpha procedure.",
	})
	manifest, err := trailconfig.Ensure(ctx, traceID)
	if err != nil {
		t.Fatal(err)
	}

	started := time.Now().UTC().Add(-2 * time.Minute)
	writeCompletedRunCfg(t, repo, traceID, started, completedRunCfg{
		AgentID: "agent-corrupt", ConfigRef: manifest.InitialConfigRef, ConfigRevision: manifest.ConfigRevision,
		ProviderSessionID: "sess-corrupt",
	})

	// The snapshot binds but does not resolve: the ledger was never an
	// inventory entry, so writing it into the frozen tree after capture leaves
	// every captured file matching its hash (trailconfig.BindRef succeeds) while
	// skills.ResolveRun rejects the corrupt ledger. That is the second omission
	// branch, which the unknown-ConfigRef case in the test above never reaches.
	snapshotDir := trailconfig.SnapshotDir(repo, traceID)
	for _, snapshot := range manifest.Snapshots {
		if snapshot.ConfigRef == manifest.InitialConfigRef {
			snapshotDir = filepath.Join(trailconfig.ConfigDir(repo, traceID), filepath.FromSlash(snapshot.Path))
			break
		}
	}
	ledger := filepath.Join(snapshotDir, trailconfig.SnapshotTreeDirName, ".paseka", skills.LedgerName)
	if err := os.WriteFile(ledger, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A readable transcript keeps the used half from reporting its own,
	// unrelated transcript omission, so UsedOmitted must carry the offered
	// set's reason rather than fall back to "no provider session".
	lookup := usageLookup(map[string]adapters.Transcript{"sess-corrupt": toolCallTranscript()})

	detail, ok, err := hiveview.GetTrace(ctx, traceID)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("trace %q not found", traceID)
	}
	var run hiveview.RunView
	for _, candidate := range detail.Runs {
		if candidate.AgentID == "agent-corrupt" {
			run = candidate
		}
	}
	if run.AgentID == "" {
		t.Fatalf("run agent-corrupt missing from the trace view: %+v", detail.Runs)
	}

	entry := loadRunSkillsExport(ctx, traceID, run, lookup, 0)
	if entry.ConfigRef != manifest.InitialConfigRef {
		t.Fatalf("ConfigRef = %q, want the pinned snapshot %q", entry.ConfigRef, manifest.InitialConfigRef)
	}
	if !strings.Contains(entry.Omitted, "corrupt") {
		t.Fatalf("Omitted = %q, want the corrupt ledger's reason", entry.Omitted)
	}
	if entry.None || len(entry.Offered) != 0 {
		t.Fatalf("a corrupt snapshot read as an offered set: none=%v offered=%v", entry.None, entry.Offered)
	}
	if entry.UsedOmitted != entry.Omitted {
		t.Fatalf("UsedOmitted = %q, want the same reason as the offered omission %q", entry.UsedOmitted, entry.Omitted)
	}

	noneMessage := "none — the run's pinned configuration offered no skills."
	for _, format := range []Format{FormatMarkdown, FormatHTML} {
		text := exportSkills(t, ctx, traceID, format, lookup)
		if !strings.Contains(text, "offered skills unavailable:") {
			t.Fatalf("%s export omitted the corrupt-snapshot reason:\n%s", format, text)
		}
		if !strings.Contains(text, "used skills unavailable:") {
			t.Fatalf("%s export omitted the used-skills reason:\n%s", format, text)
		}
		if strings.Contains(text, noneMessage) {
			t.Fatalf("%s export read a corrupt snapshot as an empty set:\n%s", format, text)
		}
		if format == FormatMarkdown {
			// Markdown renders the reason verbatim; HTML escapes it, so the
			// exact text is asserted once and the labels above cover parity.
			if !strings.Contains(text, "offered skills unavailable: "+entry.Omitted) {
				t.Fatalf("markdown export missing the full omission reason %q:\n%s", entry.Omitted, text)
			}
			if !strings.Contains(text, "used skills unavailable: "+entry.UsedOmitted) {
				t.Fatalf("markdown export missing the full used reason %q:\n%s", entry.UsedOmitted, text)
			}
		}
	}
}

func TestExportSkillsUsesEachRunsOwnPinnedSnapshot(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-skills-pinned"
	writeSkillsExportColony(t, repo, []string{"alpha"}, map[string]string{
		"alpha": "Alpha procedure.",
	})
	first, err := trailconfig.Ensure(ctx, traceID)
	if err != nil {
		t.Fatal(err)
	}

	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-2*time.Minute), completedRunCfg{
		AgentID: "agent-a", ConfigRef: first.InitialConfigRef, ConfigRevision: first.ConfigRevision,
	})

	// The trail changes mid-flight: the role now lists beta, and alpha is gone
	// from the store. Only an explicit configuration application adopts it.
	removeSkillExportEntry(t, repo, "alpha")
	writeSkillsExportColony(t, repo, []string{"beta"}, map[string]string{
		"beta": "Beta procedure.",
	})
	applied, err := trailconfig.Apply(trailconfig.ApplyOptions{
		Context: ctx, TraceID: traceID, Source: trailconfig.SourceColony,
		Actor: "operator", Reason: "mid-trail skills change",
	})
	if err != nil {
		t.Fatal(err)
	}
	if applied.NewRef == first.InitialConfigRef {
		t.Fatal("mid-trail configuration did not change")
	}
	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-time.Minute), completedRunCfg{
		AgentID: "agent-b", ConfigRef: applied.Manifest.ActiveConfigRef, ConfigRevision: applied.Manifest.ConfigRevision,
	})

	path, err := ExportTrace(ctx, Options{
		TraceID: traceID, OutputDir: t.TempDir(), Format: FormatMarkdown, Include: mustInclude(t, "skills"),
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	section := text[strings.Index(text, "## Skills offered"):]
	if got := strings.Count(section, "**alpha**"); got != 1 {
		t.Fatalf("alpha appears %d times, want once:\n%s", got, section)
	}
	if got := strings.Count(section, "**beta**"); got != 1 {
		t.Fatalf("beta appears %d times, want once:\n%s", got, section)
	}
	aRun := strings.Index(section, "agent-a")
	bRun := strings.Index(section, "agent-b")
	alpha := strings.Index(section, "**alpha**")
	beta := strings.Index(section, "**beta**")
	if aRun < 0 || alpha < aRun || bRun < 0 || beta < bRun {
		t.Fatalf("each run must carry its own offered set (agent-a=%d alpha=%d agent-b=%d beta=%d):\n%s",
			aRun, alpha, bRun, beta, section)
	}
	if alpha > bRun {
		t.Fatalf("run agent-b was exported against the old snapshot:\n%s", section)
	}
	if beta < aRun || beta < alpha {
		t.Fatalf("run agent-a was exported against the new snapshot:\n%s", section)
	}
	for _, want := range []string{first.InitialConfigRef, applied.Manifest.ActiveConfigRef} {
		if !strings.Contains(text, want) {
			t.Fatalf("skills export missing pinned ref %q:\n%s", want, text)
		}
	}
}

func TestOutputFilename(t *testing.T) {
	got := OutputFilename("my-project", "trace-abc123", FormatHTML)
	want := "paseka-export-my-project-trace-abc123.html"
	if got != want {
		t.Fatalf("OutputFilename() = %q, want %q", got, want)
	}
	got = OutputFilename("my-project", "trace-abc123", FormatMarkdown)
	want = "paseka-export-my-project-trace-abc123.md"
	if got != want {
		t.Fatalf("OutputFilename(md) = %q, want %q", got, want)
	}
}

func TestOutputFilenameSanitizesUnsafeChars(t *testing.T) {
	got := OutputFilename("org/repo", "trace:bad", FormatHTML)
	if strings.Contains(got, "/") || strings.Contains(got, ":") {
		t.Fatalf("OutputFilename() = %q, expected sanitized", got)
	}
}

func TestRenderHTMLContainsTraceData(t *testing.T) {
	data := TraceExportData{
		Slug:       "demo-hive",
		ColonyRoot: "/tmp/colony",
		ExportedAt: time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC),
		Trace: hiveview.TraceDetailView{
			TraceSummaryView: hiveview.TraceSummaryView{
				TraceID:        "trace-test-1",
				LastActivityAt: time.Date(2026, 7, 10, 11, 0, 0, 0, time.UTC),
				RunCount:       1,
				TaskCount:      1,
			},
			Tasks: []hiveview.TaskSummaryView{{
				TaskID: "task-1",
				Title:  "Survey codebase",
				Status: "ready",
				Bee:    "scout",
			}},
		},
		Runs: []hiveview.RunView{{
			TraceID:   "trace-test-1",
			AgentID:   "agent-1",
			Bee:       "scout",
			State:     "completed",
			StartedAt: time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC),
		}},
		Events: []hiveview.EventFeedItem{{
			Type:        protocol.EventSignal,
			PayloadKind: "task.ready",
			CreatedAt:   time.Date(2026, 7, 10, 10, 5, 0, 0, time.UTC),
			TraceID:     "trace-test-1",
			AgentID:     "agent-1",
			Bee:         "scout",
			Summary:     "Task ready: Survey codebase",
		}},
	}

	html, err := RenderHTML(data)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	body := string(html)
	for _, want := range []string{
		"Paseka export 🐝",
		"trace-test-1",
		"demo-hive",
		"SIGNAL",
		"Survey codebase",
		"fonts.googleapis.com",
		"JetBrains Mono",
		"Show raw JSON",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("HTML missing %q", want)
		}
	}
}

func honeyOverviewData(budget, remaining, added int) TraceExportData {
	return TraceExportData{
		Slug:       "demo-hive",
		ColonyRoot: "/tmp/colony",
		ExportedAt: time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC),
		Trace: hiveview.TraceDetailView{
			TraceSummaryView: hiveview.TraceSummaryView{
				TraceID:         "trace-honey",
				LastActivityAt:  time.Date(2026, 7, 10, 11, 0, 0, 0, time.UTC),
				EnergyBudget:    budget,
				EnergyRemaining: remaining,
				EnergyAdded:     added,
			},
		},
	}
}

func renderHoneyOverviews(t *testing.T, data TraceExportData) (string, string) {
	t.Helper()
	md, err := RenderMarkdown(data)
	if err != nil {
		t.Fatalf("RenderMarkdown: %v", err)
	}
	htmlDoc, err := RenderHTML(data)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	return string(md), string(htmlDoc)
}

func TestHoneyReserveOverviewSeededWithTopUp(t *testing.T) {
	md, htmlDoc := renderHoneyOverviews(t, honeyOverviewData(12, 6, 8))
	for _, want := range []string{"- **Honey reserve:** 6/20 remaining", "- seed 12 · topped 8"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q in:\n%s", want, md)
		}
	}
	for _, want := range []string{"6/20 remaining", "seed 12 · topped 8"} {
		if !strings.Contains(htmlDoc, want) {
			t.Fatalf("HTML missing %q in:\n%s", want, htmlDoc)
		}
	}
	for _, body := range []string{md, htmlDoc} {
		if strings.Contains(body, "6 / 20") {
			t.Fatalf("primary should read 6/20 remaining, not spaced arithmetic:\n%s", body)
		}
	}
}

func TestHoneyReserveOverviewSeededWithoutTopUp(t *testing.T) {
	md, htmlDoc := renderHoneyOverviews(t, honeyOverviewData(12, 6, 0))
	for _, body := range []string{md, htmlDoc} {
		if !strings.Contains(body, "6/12 remaining") {
			t.Fatalf("missing 6/12 remaining in:\n%s", body)
		}
		if strings.Contains(body, "seed 12 · topped") {
			t.Fatalf("no top-up provenance expected in:\n%s", body)
		}
	}
}

func TestHoneyReserveOverviewUnseededOmitsReserve(t *testing.T) {
	md, htmlDoc := renderHoneyOverviews(t, honeyOverviewData(0, 4, 0))
	for _, body := range []string{md, htmlDoc} {
		if strings.Contains(body, "Honey reserve") {
			t.Fatalf("unseeded trail should not render a reserve in:\n%s", body)
		}
		if strings.Contains(body, "/ 0") || strings.Contains(body, "/0") {
			t.Fatalf("unseeded trail should never show a zero denominator in:\n%s", body)
		}
	}
}

func TestExportTraceWritesFile(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-export"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	outDir := t.TempDir()
	path, err := ExportTrace(ctx, exportOptions(traceID, outDir))
	if err != nil {
		t.Fatalf("ExportTrace: %v", err)
	}
	if !strings.HasSuffix(path, "paseka-export-"+ctx.Slug+"-"+traceID+".html") {
		t.Fatalf("unexpected path %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stat output: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), traceID) {
		t.Fatalf("export file missing trace id")
	}
	if !strings.Contains(string(body), "INSIGHT") {
		t.Fatalf("export file missing event type")
	}
}

func exportOptions(traceID, outDir string) Options {
	return Options{TraceID: traceID, OutputDir: outDir, Format: FormatHTML}
}

func TestExportTraceWritesMarkdownFile(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-export-md"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	outDir := t.TempDir()
	path, err := ExportTrace(ctx, Options{TraceID: traceID, OutputDir: outDir, Format: FormatMarkdown})
	if err != nil {
		t.Fatalf("ExportTrace: %v", err)
	}
	if !strings.HasSuffix(path, "paseka-export-"+ctx.Slug+"-"+traceID+".md") {
		t.Fatalf("unexpected path %q", path)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"# Paseka export",
		traceID,
		"## Overview",
		"## Tasks",
		"## Runs",
		"## Timeline",
		"INSIGHT",
		"```json",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("markdown export missing %q", want)
		}
	}
}

func TestExportTraceDefaultOmitsConfigSnapshots(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-default"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	pasekaDir := filepath.Join(repo, ".paseka")
	if err := os.MkdirAll(filepath.Join(pasekaDir, "bees"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pasekaDir, "colony.yaml"), []byte("slug: export-test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pasekaDir, "bees", "scout.yaml"), []byte("role: scout\nadapter: cursor\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pasekaDir, "bees", "scout.local.yaml"), []byte("prompt_template: secret.local\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	path, err := ExportTrace(ctx, Options{TraceID: traceID, OutputDir: outDir, Format: FormatMarkdown})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, forbidden := range []string{
		"## Colony",
		"## Bees",
		"role: scout",
		"secret.local",
		"scout.local.yaml",
		"#### Agent log",
		"omitted:",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("default export should not contain %q:\n%s", forbidden, text)
		}
	}
}

func TestExportTraceIncludeUsageAndDurations(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-usage"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-2*time.Minute), &protocol.Usage{
		InputTokens:  120,
		OutputTokens: 30,
	})

	include, err := ParseInclude([]string{"usage", "durations"})
	if err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: outDir,
		Format:    FormatMarkdown,
		Include:   include,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"**Usage:** in 120 / out 30",
		"**Duration:**",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("export missing %q:\n%s", want, text)
		}
	}
}

func TestExportTraceIncludeUsageCompactTokens(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-usage-compact"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-2*time.Minute), &protocol.Usage{
		InputTokens:     874823,
		OutputTokens:    85988,
		CacheReadTokens: 12300544,
	})

	include, err := ParseInclude([]string{"usage"})
	if err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: outDir,
		Format:    FormatMarkdown,
		Include:   include,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"**Usage:** in 880k / out 86k (874823 / 85988, cache read 12300544), 1 runs with usage",
		"**Usage:** in 880k / out 86k (874823 / 85988, cache read 12300544)\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("export missing %q:\n%s", want, text)
		}
	}
}

func TestExportTraceIncludeBeesOmitsLocalOverlay(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-bees"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	pasekaDir := filepath.Join(repo, ".paseka")
	if err := os.MkdirAll(filepath.Join(pasekaDir, "bees"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pasekaDir, "bees", "scout.yaml"), []byte("role: scout\nadapter: cursor\nprompt_template: prompts/scout.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pasekaDir, "bees", "scout.local.yaml"), []byte("prompt_template: prompts/local-only.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	include, err := ParseInclude([]string{"bees"})
	if err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: outDir,
		Format:    FormatMarkdown,
		Include:   include,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"## Bees",
		"prompts/scout.md",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("export missing %q:\n%s", want, text)
		}
	}
	for _, forbidden := range []string{
		"local-only.md",
		"scout.local.yaml",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("export should not contain %q:\n%s", forbidden, text)
		}
	}
}

func mustInclude(t *testing.T, flags ...string) IncludeSet {
	t.Helper()
	include, err := ParseInclude(flags)
	if err != nil {
		t.Fatal(err)
	}
	return include
}

func TestExportTraceIncludeColonyYAML(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-colony"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)
	if err := os.MkdirAll(filepath.Join(repo, ".paseka"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".paseka", "colony.yaml"), []byte("slug: export-test\ndefaults:\n  default_bee: scout\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: outDir,
		Format:    FormatMarkdown,
		Include:   mustInclude(t, "colony"),
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"## Colony",
		"```yaml",
		"default_bee: scout",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("export missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "No colony.yaml found") {
		t.Fatalf("unexpected missing note:\n%s", text)
	}
}

func TestExportTraceIncludeColonyMissing(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-colony-missing"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: t.TempDir(),
		Format:    FormatMarkdown,
		Include:   mustInclude(t, "colony"),
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "## Colony") || !strings.Contains(text, "_No colony.yaml found._") {
		t.Fatalf("missing colony note:\n%s", text)
	}
	if strings.Contains(text, "```yaml\n_No colony.yaml found._") {
		t.Fatalf("missing note should not be fenced as yaml:\n%s", text)
	}
}

func TestExportTraceIncludeColonyReadError(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-colony-err"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)
	if err := os.MkdirAll(filepath.Join(repo, ".paseka", "colony.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: t.TempDir(),
		Format:    FormatMarkdown,
		Include:   mustInclude(t, "colony"),
	})
	if err == nil {
		t.Fatal("expected error when colony.yaml is a directory")
	}
}

func TestExportTraceIncludeArtifacts(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-artifacts-export"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)
	comb := filepath.Join(repo, ".paseka", "runs", traceID, "artifacts")
	if err := os.MkdirAll(comb, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(comb, "brief.md"), []byte("# Brief\ninline"), 0o644); err != nil {
		t.Fatal(err)
	}

	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: t.TempDir(),
		Format:    FormatMarkdown,
		Include:   mustInclude(t, "artifacts"),
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{"## Trail artifacts", "brief.md", "# Brief", "inline"} {
		if !strings.Contains(text, want) {
			t.Fatalf("export missing %q:\n%s", want, text)
		}
	}
}

func TestExportTraceIncludeCues(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-cues"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)
	if err := os.MkdirAll(filepath.Join(repo, ".paseka", "cues"), 0o755); err != nil {
		t.Fatal(err)
	}
	cue := `description: Intake
emit: signal
type: SIGNAL
kind: feature.requested
title: "{{.Title}}"
`
	if err := os.WriteFile(filepath.Join(repo, ".paseka", "cues", "feature.yaml"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}

	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: t.TempDir(),
		Format:    FormatMarkdown,
		Include:   mustInclude(t, "cues"),
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"## Cues",
		"### feature",
		"kind: feature.requested",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("export missing %q:\n%s", want, text)
		}
	}
}

func TestExportTraceIncludeCuesEmpty(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-cues-empty"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: t.TempDir(),
		Format:    FormatMarkdown,
		Include:   mustInclude(t, "cues"),
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "## Cues") || !strings.Contains(text, "_No cues found._") {
		t.Fatalf("empty cues note missing:\n%s", text)
	}
}

func TestExportTraceIncludeBeesEmpty(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-bees-empty"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: t.TempDir(),
		Format:    FormatMarkdown,
		Include:   mustInclude(t, "bees"),
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "## Bees") || !strings.Contains(text, "_No bee YAML found._") {
		t.Fatalf("empty bees note missing:\n%s", text)
	}
}

func TestRenderHTMLIncludeSections(t *testing.T) {
	data := TraceExportData{
		Slug: "demo",
		Trace: hiveview.TraceDetailView{
			TraceSummaryView: hiveview.TraceSummaryView{TraceID: "trace-1"},
		},
		Include: mustInclude(t, "bees", "colony", "cues"),
		BeeYAML: []NamedYAML{{Name: "scout", Path: ".paseka/bees/scout.yaml", Content: "role: scout\n"}},
		ColonyYAML: &NamedYAML{
			Name:    "colony.yaml",
			Path:    ".paseka/colony.yaml",
			Content: "slug: demo\n",
		},
		CueYAML: []NamedYAML{{Name: "feature", Path: ".paseka/cues/feature.yaml", Content: "emit: signal\n"}},
	}
	html, err := RenderHTML(data)
	if err != nil {
		t.Fatal(err)
	}
	body := string(html)
	for _, want := range []string{
		"<h2>Bees</h2>",
		"role: scout",
		"<h2>Colony</h2>",
		"slug: demo",
		"<h2>Cues</h2>",
		"emit: signal",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("HTML missing %q", want)
		}
	}
}

func TestRenderHTMLColonyMissingNote(t *testing.T) {
	data := TraceExportData{
		Slug: "demo",
		Trace: hiveview.TraceDetailView{
			TraceSummaryView: hiveview.TraceSummaryView{TraceID: "trace-1"},
		},
		Include: mustInclude(t, "colony"),
		ColonyYAML: &NamedYAML{
			Name:    "colony.yaml",
			Path:    ".paseka/colony.yaml",
			Missing: true,
		},
	}
	html, err := RenderHTML(data)
	if err != nil {
		t.Fatal(err)
	}
	body := string(html)
	if !strings.Contains(body, "No colony.yaml found.") {
		t.Fatalf("HTML missing missing-file note: %s", body)
	}
	if strings.Contains(body, "<pre class=\"timeline-raw\">_No colony.yaml found._</pre>") {
		t.Fatalf("missing note should not be in yaml pre: %s", body)
	}
}

type fakeTranscriptResolver struct {
	transcript adapters.Transcript
	err        error
}

func (f fakeTranscriptResolver) ResolveTranscript(_ context.Context, _ adapters.TranscriptRequest) (adapters.Transcript, error) {
	return f.transcript, f.err
}

func exportAgentLogs(t *testing.T, ctx colony.Context, traceID string, format Format, lookup TranscriptLookup) string {
	t.Helper()
	path, err := ExportTrace(ctx, Options{
		TraceID:     traceID,
		OutputDir:   t.TempDir(),
		Format:      format,
		Include:     mustInclude(t, "agent-logs"),
		Transcripts: lookup,
	})
	if err != nil {
		t.Fatalf("ExportTrace: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestExportTraceIncludeAgentLogsOmitsWithoutProviderSessionID(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-agent-log-noid"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	text := exportAgentLogs(t, ctx, traceID, FormatMarkdown, nil)
	if !strings.Contains(text, "#### Agent log") {
		t.Fatalf("missing Agent log:\n%s", text)
	}
	if !strings.Contains(text, "_omitted: no providerSessionId_") {
		t.Fatalf("missing omit reason:\n%s", text)
	}
}

func TestExportTraceIncludeAgentLogsCursorStoreNotFound(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, repo := setupExportColony(t)
	traceID := "trace-agent-log-cursor-miss"
	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-time.Minute), completedRunCfg{
		ProviderSessionID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
	})

	md := exportAgentLogs(t, ctx, traceID, FormatMarkdown, nil)
	if !strings.Contains(md, "_omitted: store not found_") {
		t.Fatalf("cursor store omit missing:\n%s", md)
	}
}

const piSessionFixture = `{"type":"session","version":3,"id":"pi-session","timestamp":"2026-11-01T10:00:00Z"}
{"type":"model_change","provider":"anthropic","modelId":"claude"}
{"type":"message","timestamp":"2026-11-01T10:00:01Z","message":{"role":"system","content":[{"type":"text","text":"system prompt must stay out"}],"timestamp":1762077601000}}
{"type":"message","timestamp":"2026-11-01T10:00:02Z","message":{"role":"user","content":"please read docs/guide/cli.md","timestamp":1762077602000}}
{"type":"message","timestamp":"2026-11-01T10:00:03Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"weighing the guide"},{"type":"text","text":"reading the guide"},{"type":"toolCall","id":"call-1","name":"read","arguments":{"path":"docs/guide/cli.md"}}],"timestamp":1762077603000}}
{"type":"message","timestamp":"2026-11-01T10:00:04Z","message":{"role":"toolResult","toolCallId":"call-1","toolName":"read","content":[{"type":"text","text":"guide contents"}],"isError":false,"timestamp":1762077604000}}
`

func writePiSessionFixture(t *testing.T, repo, traceID, agentID, sessionID, body string) {
	t.Helper()
	dir := filepath.Join(runs.Dir{ColonyRoot: repo, TraceID: traceID, AgentID: agentID}.Root(), "pi-sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "20260101_100000_"+sessionID+".jsonl"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExportTraceIncludeAgentLogsPiRunLocalSession(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-agent-log-pi"
	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-time.Minute), completedRunCfg{
		AgentID:           "agent-pi",
		Adapter:           "pi",
		ProviderSessionID: "pi-session",
	})
	writePiSessionFixture(t, repo, traceID, "agent-pi", "pi-session", piSessionFixture)

	piMD := exportAgentLogs(t, ctx, traceID, FormatMarkdown, nil)
	for _, want := range []string{
		"#### Agent log",
		"| read | docs/guide/cli.md | call-1 |",
	} {
		if !strings.Contains(piMD, want) {
			t.Fatalf("pi agent log missing %q:\n%s", want, piMD)
		}
	}
	if strings.Contains(piMD, "not implemented") {
		t.Fatalf("pi stub omission still present:\n%s", piMD)
	}
}

func TestExportTraceIncludePiTranscriptAndReasoning(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-transcript-pi"
	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-time.Minute), completedRunCfg{
		AgentID:           "agent-pi",
		Adapter:           "pi",
		ProviderSessionID: "pi-session",
	})
	writePiSessionFixture(t, repo, traceID, "agent-pi", "pi-session", piSessionFixture)

	for _, format := range []Format{FormatMarkdown, FormatHTML} {
		transcriptBody := exportWithIncludes(t, ctx, traceID, format, nil, "transcript")
		for _, want := range []string{"please read docs/guide/cli.md", "reading the guide", "read"} {
			if !strings.Contains(transcriptBody, want) {
				t.Fatalf("format %s transcript missing %q:\n%s", format, want, transcriptBody)
			}
		}
		if strings.Contains(transcriptBody, "weighing the guide") {
			t.Fatalf("format %s transcript carried reasoning:\n%s", format, transcriptBody)
		}
		if strings.Contains(transcriptBody, "system prompt must stay out") {
			t.Fatalf("format %s transcript carried the system turn:\n%s", format, transcriptBody)
		}
		if strings.Contains(transcriptBody, "not implemented") {
			t.Fatalf("format %s kept the retired Pi stub:\n%s", format, transcriptBody)
		}

		reasoningBody := exportWithIncludes(t, ctx, traceID, format, nil, "reasoning")
		if !strings.Contains(reasoningBody, "weighing the guide") {
			t.Fatalf("format %s reasoning missing the thinking block:\n%s", format, reasoningBody)
		}
		if !strings.Contains(reasoningBody, "reading the guide") {
			t.Fatalf("format %s reasoning lost the dialogue:\n%s", format, reasoningBody)
		}
	}
}

func TestExportTraceIncludeAgentLogsUnsupportedAdapter(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-agent-log-script"
	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-time.Minute), completedRunCfg{
		Adapter:           "script",
		ProviderSessionID: "sess-1",
	})

	text := exportAgentLogs(t, ctx, traceID, FormatMarkdown, nil)
	if !strings.Contains(text, "_omitted: unsupported_") {
		t.Fatalf("unsupported omit missing:\n%s", text)
	}
}

func TestExportTraceIncludeAgentLogsResolverError(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-agent-log-err"
	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-time.Minute), completedRunCfg{
		ProviderSessionID: "cursor-uuid",
	})

	text := exportAgentLogs(t, ctx, traceID, FormatMarkdown, func(string) adapters.TranscriptResolver {
		return fakeTranscriptResolver{err: errors.New("store boom")}
	})
	if !strings.Contains(text, "_omitted: resolve error_") {
		t.Fatalf("resolve error omit missing:\n%s", text)
	}
}

func TestExportTraceIncludeAgentLogsFakeToolCalls(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-agent-log-tools"
	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-time.Minute), completedRunCfg{
		ProviderSessionID: "cursor-uuid",
	})

	lookup := func(string) adapters.TranscriptResolver {
		return fakeTranscriptResolver{transcript: toolCallTranscript(adapters.ToolCall{
			Name:   "Read",
			CallID: "call-abc",
			Args:   "docs/guide/cli.md",
		})}
	}
	md := exportAgentLogs(t, ctx, traceID, FormatMarkdown, lookup)
	for _, want := range []string{
		"#### Agent log",
		"| Read | docs/guide/cli.md | call-abc |",
		"## Timeline",
		"INSIGHT",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "TOOL_CALL") {
		t.Fatalf("timeline must not dump tool calls:\n%s", md)
	}

	html := exportAgentLogs(t, ctx, traceID, FormatHTML, lookup)
	for _, want := range []string{
		"<h3>Agent log</h3>",
		"Read",
		"call-abc",
		"docs/guide/cli.md",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HTML missing %q", want)
		}
	}
	if strings.Contains(html, "TOOL_CALL") {
		t.Fatalf("HTML timeline must not dump tool calls")
	}
}

// TestExportTraceAgentLogsFromCursorFixture pins the shipped Agent log shape
// end to end: a real Cursor transcript fixture projects to the same rows, the
// same 200-rune argument summary, the same call ids, and the same 100-row cap.
func TestExportTraceAgentLogsFromCursorFixture(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ctx, repo := setupExportColony(t)
	traceID := "trace-agent-log-fixture"
	sessionID := "11111111-2222-3333-4444-555555555555"
	writeCompletedRunCfg(t, repo, traceID, time.Now().UTC().Add(-time.Minute), completedRunCfg{
		ProviderSessionID: sessionID,
	})

	longPath := strings.Repeat("p", maxAgentLogArgsRunes+30)
	var body strings.Builder
	for i := 0; i < maxAgentLogToolCalls+5; i++ {
		path := "docs/file.go"
		if i == 0 {
			path = longPath
		}
		fmt.Fprintf(&body, `{"role":"assistant","message":{"content":[{"type":"tool_use","name":"Read","id":"call-%d","input":{"path":%q}}]}}`+"\n", i, path)
	}
	dir := filepath.Join(home, ".cursor", "projects", "fixture-project", "agent-transcripts", sessionID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sessionID+".jsonl"), []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	md := exportAgentLogs(t, ctx, traceID, FormatMarkdown, nil)
	wantArgs := strings.Repeat("p", maxAgentLogArgsRunes) + "…"
	for _, want := range []string{
		"| Name | Args | Call id |",
		"| Read | " + wantArgs + " | call-0 |",
		"| Read | docs/file.go | call-1 |",
		"| Read | docs/file.go | call-" + strconv.Itoa(maxAgentLogToolCalls-1) + " |",
		"_Showing first 100 tool calls._",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "call-"+strconv.Itoa(maxAgentLogToolCalls)) {
		t.Fatalf("markdown exceeded the 100-row cap:\n%s", md)
	}

	html := exportAgentLogs(t, ctx, traceID, FormatHTML, nil)
	for _, want := range []string{
		"<h3>Agent log</h3>",
		wantArgs,
		"call-0",
		"call-" + strconv.Itoa(maxAgentLogToolCalls-1),
		"Showing first 100 tool calls.",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HTML missing %q", want)
		}
	}
	if strings.Contains(html, "call-"+strconv.Itoa(maxAgentLogToolCalls)+"<") {
		t.Fatalf("HTML exceeded the 100-row cap")
	}
}

func TestExportCarriesRuntimeEventsAndProposalDiff(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-export-trail"
	started := time.Now().UTC().Add(-time.Minute)
	writeCompletedRun(t, repo, traceID, started, nil)

	// A proposal the runtime synthesized and the operator charged honey for: no
	// bee published either through the event CLI, and both are the trail's
	// history now that the publisher seam records them.
	proposal, err := protocol.NewEvent(traceID, "agent-1", 0, protocol.EventMutation, protocol.MutationPayload{
		Kind:    protocol.MutationCodeProposalIsolated,
		Diff:    "diff --git a/README.md b/README.md\n+feature\n",
		Summary: "add feature",
		Ref:     "trace-export-trail-agent-1.diff",
	})
	if err != nil {
		t.Fatal(err)
	}
	proposal.CreatedAt = started.Add(30 * time.Second)
	charge, err := protocol.NewEvent(traceID, "console", 0, protocol.EventSignal, map[string]any{
		"kind":   "energy.consume",
		"amount": 12,
	})
	if err != nil {
		t.Fatal(err)
	}
	charge.CreatedAt = started.Add(40 * time.Second)
	trail := runs.Trail{ColonyRoot: repo, TraceID: traceID}
	for _, ev := range []protocol.Event{proposal, charge} {
		if err := trail.AppendEvent(ev); err != nil {
			t.Fatal(err)
		}
	}

	for _, format := range []Format{FormatHTML, FormatMarkdown} {
		body, err := RenderTrace(ctx, Options{TraceID: traceID, Format: format})
		if err != nil {
			t.Fatalf("RenderTrace(%s): %v", format, err)
		}
		text := string(body)
		for _, want := range []string{
			"code.proposal.isolated",
			proposal.ID,
			// The patch reference and the inline diff travel with the event, so
			// "a proposal happened" leads to its bytes with no second lookup.
			"trace-export-trail-agent-1.diff",
			"energy.consume",
			charge.ID,
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("%s export missing %q", format, want)
			}
		}
	}
}

func TestExportTimelineMatchesTheTrailReader(t *testing.T) {
	_, repo := setupExportColony(t)
	traceID := "trace-export-consistent"
	started := time.Now().UTC().Add(-time.Minute)
	writeCompletedRun(t, repo, traceID, started, nil)

	runDir := runs.Dir{ColonyRoot: repo, TraceID: traceID, AgentID: "agent-1"}
	shared, err := protocol.NewEvent(traceID, "agent-1", 0, protocol.EventInsight, map[string]any{"kind": "run.summary", "summary": "done"})
	if err != nil {
		t.Fatal(err)
	}
	if err := runDir.AppendEvent(shared); err != nil {
		t.Fatal(err)
	}
	if err := (runs.Trail{ColonyRoot: repo, TraceID: traceID}).AppendEvent(shared); err != nil {
		t.Fatal(err)
	}

	events, err := runs.ReadTraceEvents(repo, traceID)
	if err != nil {
		t.Fatal(err)
	}
	items := hiveview.BuildEventFeedItems(repo, traceID, events)
	counts := map[string]int{}
	for _, item := range items {
		counts[item.ID]++
	}
	for id, n := range counts {
		if n != 1 {
			t.Fatalf("event %s appears %d times in the export feed, want once", id, n)
		}
	}
}

func TestExportConfigIncludeOmitsPrivateInputsAndReportsThem(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-config"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	pasekaDir := filepath.Join(repo, ".paseka")
	files := map[string]string{
		".paseka/colony.yaml":              "slug: export-test\n",
		".paseka/prompts/builder.md":       "public prompt body\n",
		".paseka/conditions/diff-large.sh": "#!/bin/sh\nexit 0\n",
	}
	for rel, content := range files {
		path := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(pasekaDir, "bees"), 0o755); err != nil {
		t.Fatal(err)
	}
	homeDir, err := colony.HomeDir(ctx.Slug)
	if err != nil {
		t.Fatal(err)
	}
	privatePath := filepath.Join(homeDir, "skills", "secret", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(privatePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(privatePath, []byte("private skill bytes\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest, err := trailconfig.Ensure(ctx, traceID)
	if err != nil {
		t.Fatal(err)
	}

	include, err := ParseInclude([]string{"config"})
	if err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	path, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: outDir,
		Format:    FormatMarkdown,
		Include:   include,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"## Configuration",
		manifest.ActiveConfigRef,
		"public prompt body",
		".paseka/conditions/diff-large.sh",
		"#!/bin/sh\nexit 0",
		"home/skills/secret/SKILL.md",
		"omitted: private configuration input is not exported",
		"Export omissions",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("config export missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "private skill bytes") {
		t.Fatalf("private input contents leaked into the export:\n%s", text)
	}

	htmlPath, err := ExportTrace(ctx, Options{
		TraceID:   traceID,
		OutputDir: outDir,
		Format:    FormatHTML,
		Include:   include,
	})
	if err != nil {
		t.Fatal(err)
	}
	htmlBody, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(htmlBody), "Configuration") || !strings.Contains(string(htmlBody), "private configuration input is not exported") {
		t.Fatalf("html config export missing classification report")
	}
	if strings.Contains(string(htmlBody), "private skill bytes") {
		t.Fatal("html config export leaked private input contents")
	}

	// The default report stays free of configuration contents.
	plain, err := ExportTrace(ctx, Options{TraceID: traceID, OutputDir: outDir, Format: FormatMarkdown})
	if err != nil {
		t.Fatal(err)
	}
	plainBody, err := os.ReadFile(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plainBody), "## Configuration") || strings.Contains(string(plainBody), "private skill bytes") {
		t.Fatalf("default export carried configuration contents:\n%s", plainBody)
	}
}

// The export header carries the shared admission projection, and the task rows
// distinguish a pending dispatch, a skipped task, and a legacy blocked task
// without rewriting the lifecycle status.
func TestExportHeaderCarriesAdmissionAndPending(t *testing.T) {
	data := TraceExportData{
		Slug:       "demo",
		ColonyRoot: "/tmp/colony",
		ExportedAt: time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC),
		Trace: hiveview.TraceDetailView{
			TraceSummaryView: hiveview.TraceSummaryView{
				TraceID:      "trace-1",
				Paused:       true,
				PauseReason:  "Honey reserve exhausted",
				PendingCount: 2,
			},
			Tasks: []hiveview.TaskSummaryView{
				{TaskID: "task-1", Title: "Held work", Status: "ready", Pending: true},
				{TaskID: "task-2", Title: "Superseded work", Status: "skipped"},
				{TaskID: "task-3", Title: "Legacy work", Status: "blocked"},
			},
		},
	}

	md, err := RenderMarkdown(data)
	if err != nil {
		t.Fatal(err)
	}
	mdBody := string(md)
	for _, want := range []string{
		"Dispatch admission: paused — Honey reserve exhausted · 2 pending",
		"ready · pending dispatch",
		"— skipped",
		"— blocked",
	} {
		if !strings.Contains(mdBody, want) {
			t.Fatalf("markdown export missing %q:\n%s", want, mdBody)
		}
	}

	htmlDoc, err := RenderHTML(data)
	if err != nil {
		t.Fatal(err)
	}
	htmlBody := string(htmlDoc)
	for _, want := range []string{
		"Dispatch admission: paused",
		"Honey reserve exhausted",
		"2 pending",
		"pending dispatch",
		"skipped",
		"blocked",
	} {
		if !strings.Contains(htmlBody, want) {
			t.Fatalf("html export missing %q", want)
		}
	}
}

// writeExportConditionDecision seeds one skip so the export has the same durable
// record `paseka inspect conditions` projects.
func writeExportConditionDecision(t *testing.T, repo, traceID string) {
	t.Helper()
	decision := runs.ConditionDecision{
		SchemaVersion:  runs.ConditionSchemaVersion,
		EvaluationID:   "cond-export-skip",
		EvaluatedAt:    time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
		TraceID:        traceID,
		EventID:        "evt-proposal",
		EventType:      "MUTATION",
		EventKind:      "code.proposal.isolated",
		EventAgentID:   "agent-producer",
		Bee:            "presenter",
		RuleIndex:      2,
		Command:        []string{"sh", ".paseka/conditions/diff-large.sh"},
		CommandHash:    "sha256:abc123",
		ConfigRef:      "sha256:config",
		ConfigRevision: 4,
		Workspace:      "trace",
		TimeoutMs:      10000,
		ExitCode:       1,
		Verdict:        "skip",
		DurationMs:     42,
		StderrTail:     "diff is 120 lines, below the threshold",
		OnError:        "run",
	}
	if _, err := runs.WriteConditionDecision(repo, decision, nil, []byte(decision.StderrTail+"\n")); err != nil {
		t.Fatal(err)
	}
}

func TestExportCarriesConditionDecisions(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-condition-export"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)
	writeExportConditionDecision(t, repo, traceID)

	for _, format := range []Format{FormatMarkdown, FormatHTML} {
		t.Run(string(format), func(t *testing.T) {
			out, err := ExportTrace(ctx, Options{TraceID: traceID, OutputDir: t.TempDir(), Format: format})
			if err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			text := string(body)
			for _, want := range []string{
				"Condition decisions",
				"presenter",
				"MUTATION",
				"code.proposal.isolated",
				"rule 2",
				"skip",
				"exit 1",
				"42ms",
				"diff is 120 lines, below the threshold",
			} {
				if !strings.Contains(text, want) {
					t.Fatalf("%s export missing %q:\n%s", format, want, text)
				}
			}
		})
	}
}

func TestExportStatesNoConditionDecisionsExplicitly(t *testing.T) {
	ctx, repo := setupExportColony(t)
	traceID := "trace-no-condition-export"
	writeCompletedRun(t, repo, traceID, time.Now().UTC().Add(-time.Minute), nil)

	for _, format := range []Format{FormatMarkdown, FormatHTML} {
		t.Run(string(format), func(t *testing.T) {
			out, err := ExportTrace(ctx, Options{TraceID: traceID, OutputDir: t.TempDir(), Format: format})
			if err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), "No condition decisions recorded for this trail.") {
				t.Fatalf("%s export lacks the explicit empty state:\n%s", format, body)
			}
		})
	}
}
