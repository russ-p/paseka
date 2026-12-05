package export

import (
	"fmt"
	"strings"
	"time"

	"github.com/russ-p/paseka/internal/hiveview"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
)

// formatAdmissionLine reads the shared trail admission projection for the
// report header. A paused trail names the recorded reason and the work waiting;
// an admitting trail still prints its pending count, so an empty queue is
// evidence rather than an omission. The header never rewrites a task status.
func formatAdmissionLine(trace hiveview.TraceSummaryView) string {
	state := "admitting"
	if trace.Paused {
		state = "paused"
		if reason := strings.TrimSpace(trace.PauseReason); reason != "" {
			state = "paused — " + reason
		}
	}
	return fmt.Sprintf("Dispatch admission: %s · %d pending", state, trace.PendingCount)
}

func formatUsageAggregate(u *runs.UsageAggregate) string {
	if u == nil || u.RunCountWithUsage == 0 {
		return ""
	}
	parts := []string{
		formatUsageHead(u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens),
		fmt.Sprintf("%d runs with usage", u.RunCountWithUsage),
	}
	return strings.Join(parts, ", ")
}

func formatUsageTokens(u *protocol.Usage) string {
	if u == nil {
		return ""
	}
	if u.InputTokens == 0 && u.OutputTokens == 0 && u.CacheReadTokens == 0 && u.CacheWriteTokens == 0 && u.DurationMs == 0 {
		return ""
	}
	parts := []string{
		formatUsageHead(u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens),
	}
	if u.DurationMs > 0 {
		parts = append(parts, fmt.Sprintf("adapter %s", formatDuration(time.Duration(u.DurationMs)*time.Millisecond)))
	}
	return strings.Join(parts, ", ")
}

func formatUsageHead(in, out, cacheRead, cacheWrite int64) string {
	segments := []string{fmt.Sprintf("%d / %d", in, out)}
	if cacheRead > 0 {
		segments = append(segments, fmt.Sprintf("cache read %d", cacheRead))
	}
	if cacheWrite > 0 {
		segments = append(segments, fmt.Sprintf("cache write %d", cacheWrite))
	}
	if in < 1000 && out < 1000 {
		segments[0] = fmt.Sprintf("in %d / out %d", in, out)
		return strings.Join(segments, ", ")
	}
	return fmt.Sprintf("in %s / out %s (%s)", compactTokenCount(in), compactTokenCount(out), strings.Join(segments, ", "))
}

func compactTokenCount(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	k := (n + 500) / 1000
	if k >= 100 {
		k = ((k + 5) / 10) * 10
	}
	if k >= 1000 {
		m := k / 1000
		rem := k % 1000
		if rem == 0 {
			return fmt.Sprintf("%dM", m)
		}
		if rem%100 == 0 {
			return fmt.Sprintf("%d.%dM", m, rem/100)
		}
		return fmt.Sprintf("%d.%02dM", m, rem/10)
	}
	return fmt.Sprintf("%dk", k)
}

// conditionReason is the script's own explanation, preferring stderr because
// that is where a predicate normally writes why it declined. stdout is the
// fallback so a script that explains itself on the ordinary stream is not
// silent in the audit.
func conditionReason(d runs.ConditionDecision) string {
	if reason := strings.TrimSpace(d.StderrTail); reason != "" {
		return strings.TrimRight(reason, "\r\n")
	}
	return strings.TrimRight(strings.TrimSpace(d.StdoutTail), "\r\n")
}

// conditionReasonLabel names which stream the reason came from, so an export
// never implies a silent script when stdout carried the explanation.
func conditionReasonLabel(d runs.ConditionDecision) string {
	if strings.TrimSpace(d.StderrTail) != "" {
		return "reason (stderr)"
	}
	if strings.TrimSpace(d.StdoutTail) != "" {
		return "reason (stdout)"
	}
	return ""
}

func conditionFlags(d runs.ConditionDecision) string {
	var flags []string
	if d.TimedOut {
		flags = append(flags, "timed out")
	}
	if d.Signaled {
		signal := "signaled"
		if strings.TrimSpace(d.Signal) != "" {
			signal += " (" + d.Signal + ")"
		}
		flags = append(flags, signal)
	}
	if d.Truncated {
		flags = append(flags, "output truncated")
	}
	return strings.Join(flags, ", ")
}

func conditionBadgeClass(verdict string) string {
	switch strings.ToLower(strings.TrimSpace(verdict)) {
	case "run":
		return "ok"
	case "skip":
		return "warn"
	case "error":
		return "failed"
	default:
		return ""
	}
}

func conditionPatternNote(pattern string) string {
	switch pattern {
	case runs.ConditionPatternAllSkip:
		return "every evaluation skipped; the rule currently admits nothing"
	case runs.ConditionPatternAllError:
		return "every evaluation errored; the predicate is broken"
	default:
		return ""
	}
}

func formatMilliseconds(ms int64) string {
	return formatDuration(time.Duration(ms) * time.Millisecond)
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

func formatWallDuration(run hiveview.RunView) string {
	if run.FinishedAt == nil || run.StartedAt.IsZero() {
		return ""
	}
	return formatDuration(run.FinishedAt.Sub(run.StartedAt))
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	minutes := int(d / time.Minute)
	seconds := int((d % time.Minute) / time.Second)
	if minutes < 60 {
		if seconds == 0 {
			return fmt.Sprintf("%dm", minutes)
		}
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}
	hours := minutes / 60
	minutes = minutes % 60
	if minutes == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh %dm", hours, minutes)
}
