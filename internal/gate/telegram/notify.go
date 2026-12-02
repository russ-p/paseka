package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/russ-p/paseka/internal/bus"
	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/hiveview"
	"github.com/russ-p/paseka/internal/homestate"
	"github.com/russ-p/paseka/internal/invites"
	"github.com/russ-p/paseka/internal/logging"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/trailview"
)

// Notifier pushes invite notifications from the bus and startup reconcile with dedup.
type Notifier struct {
	Colony     colony.Context
	Config     Config
	Bot        BotAPI
	state      *NotifyState
	ledger     taskledger.Ledger
	subscriber bus.EventSubscriber
	close      func()
}

// NewNotifier prepares notify dedup state and NATS for the gate process.
func NewNotifier(ctx colony.Context, cfg Config, bot BotAPI) (*Notifier, error) {
	state, err := LoadNotifyState(ctx.Slug)
	if err != nil {
		return nil, err
	}
	client, err := bus.ConnectColony(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("telegram gate: nats: %w", err)
	}
	if client == nil {
		return nil, fmt.Errorf("telegram gate: nats url not configured in home config")
	}
	var ledger taskledger.Ledger
	if kv, err := client.JetStream().KeyValue(bus.TaskLedgerBucket(ctx.Slug)); err == nil {
		ledger = taskledger.NewKVLedger(kv)
	}
	return &Notifier{
		Colony:     ctx,
		Config:     cfg,
		Bot:        bot,
		state:      state,
		ledger:     ledger,
		subscriber: client,
		close:      client.Close,
	}, nil
}

// Close releases the NATS connection.
func (n *Notifier) Close() {
	if n.close != nil {
		n.close()
		n.close = nil
	}
}

// Run reconciles pending state, then subscribes to live bus events until ctx ends.
func (n *Notifier) Run(ctx context.Context) error {
	log := logging.Component("gate.telegram.notify")
	if n.Config.Notify.Mode(NotifyCategoryInvites).Enabled() {
		if err := n.ReconcilePendingInvites(ctx); err != nil {
			log.Warn("invite reconcile failed", logging.F("error", err.Error()))
		}
	}
	if err := n.ReconcileTaskStatuses(ctx); err != nil {
		log.Warn("task reconcile failed", logging.F("error", err.Error()))
	}

	durable := GateConsumerName(n.Colony.Slug)
	sub, err := n.subscriber.SubscribeEvents(durable, n.handleEvent)
	if err != nil {
		return err
	}
	defer func() { _ = sub.Unsubscribe() }()

	log.Info("bus subscription active", logging.F("durable", durable))
	go n.watchPublishedPRs(ctx)
	<-ctx.Done()
	return ctx.Err()
}

func (n *Notifier) watchPublishedPRs(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	_ = n.notifyPublishedPRs(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = n.notifyPublishedPRs(ctx)
		}
	}
}

func (n *Notifier) notifyPublishedPRs(ctx context.Context) error {
	_ = ctx
	entries, err := homestate.ListPullRequests(n.Colony.Slug)
	if err != nil {
		return err
	}
	mode := n.Config.Notify.Mode(NotifyCategoryReviewFinal)
	if !mode.Enabled() {
		return nil
	}
	for _, pr := range entries {
		if strings.TrimSpace(pr.URL) == "" {
			continue
		}
		state := strings.TrimSpace(pr.State)
		if state == "" {
			state = "open"
		}
		if pr.LastNotifiedState == state {
			continue
		}
		// Pull-request notifications are delivery announcements. A fork can
		// never publish one; if a record is left behind by an older runtime,
		// do not present it as ordinary delivery.
		scope, ok := n.trailScope(pr.TraceID)
		if !ok {
			continue
		}
		if scope.Experimental {
			logging.Component("gate.telegram.notify").Warn(
				"skipping pull request notification for experimental trail",
				logging.F("traceId", pr.TraceID))
			continue
		}
		text := FormatPullRequestCard(pr)
		key := "pr:" + pr.TraceID + ":" + state
		if err := n.broadcast(text, tgbotapi.InlineKeyboardMarkup{}, key, mode.Silent()); err != nil {
			return err
		}
		_ = homestate.MarkPullRequestNotified(n.Colony.Slug, pr.TraceID, state)
	}
	return nil
}

// ReconcilePendingInvites pushes cards for pending invites not yet deduped.
func (n *Notifier) ReconcilePendingInvites(ctx context.Context) error {
	entries, err := homestate.ListInvites(n.Colony.Slug, protocol.InviteStatusPending, "")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := n.pushInvite(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// ReconcileTaskStatuses pushes cards for blocked/failed/review-gated tasks not yet deduped.
// Completed tasks are live-only (not reconciled on gate restart).
func (n *Notifier) ReconcileTaskStatuses(ctx context.Context) error {
	board, err := hiveview.ListTaskBoard(n.Colony)
	if err != nil {
		return err
	}
	for _, group := range board.Groups {
		status := protocol.TaskStatus(group.Status)
		for _, item := range group.Tasks {
			task := n.lookupTask(item.TraceID, item.TaskID)
			task.Status = status
			cat, ok := classifyTaskStatus(task, status)
			if !ok || !n.Config.Notify.Mode(cat).Enabled() {
				continue
			}
			if err := n.pushTaskStatus(ctx, item.TraceID, task, status); err != nil {
				return err
			}
		}
	}
	return nil
}

func (n *Notifier) handleEvent(ev protocol.Event) error {
	// Fork events use ordinary subjects and envelopes. Resolve the trail's
	// lineage before acting so an experiment is never notified as if it were
	// ordinary work, and an unresolvable scope is not guessed at.
	if _, ok := n.trailScope(ev.TraceID); !ok {
		return nil
	}
	switch ev.Type {
	case protocol.EventSignal:
		return n.handleSignalEvent(ev)
	case protocol.EventVerification:
		if protocol.PayloadKind(ev.Payload) != string(protocol.TaskEventCompleted) {
			return nil
		}
		return n.handleTaskCompletedEvent(ev)
	default:
		return nil
	}
}

func (n *Notifier) handleSignalEvent(ev protocol.Event) error {
	kind := protocol.PayloadKind(ev.Payload)
	switch {
	case kind == string(protocol.SignalSessionInvite):
		return n.handleInviteEvent(ev)
	case protocol.IsEnergyObservation(kind):
		return n.handleEnergyObservationEvent(ev)
	case kind == string(protocol.TaskEventStatus):
		return n.handleTaskStatusEvent(ev)
	default:
		return nil
	}
}

func (n *Notifier) handleInviteEvent(ev protocol.Event) error {
	if !n.Config.Notify.Mode(NotifyCategoryInvites).Enabled() {
		return nil
	}
	var payload protocol.SessionInvitePayload
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		return fmt.Errorf("telegram gate: parse session.invite: %w", err)
	}
	if payload.Status != protocol.InviteStatusPending {
		return nil
	}
	svc := &invites.Service{Colony: n.Colony}
	if err := svc.ProjectEvent(ev); err != nil {
		return err
	}
	entry := homestate.InviteEntry{
		InviteID:    payload.InviteID,
		TraceID:     ev.TraceID,
		Bee:         payload.Bee,
		Intent:      payload.Intent,
		Task:        payload.Task,
		Status:      payload.Status,
		ArtifactRef: payload.ArtifactRef,
	}
	return n.pushInvite(context.Background(), entry)
}

func (n *Notifier) handleTaskStatusEvent(ev protocol.Event) error {
	var payload protocol.TaskStatusPayload
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		return fmt.Errorf("telegram gate: parse task.status: %w", err)
	}
	task := n.lookupTask(ev.TraceID, payload.TaskID)
	task.Status = payload.Status
	if payload.Summary != "" {
		task.Summary = payload.Summary
	}
	cat, ok := classifyTaskStatus(task, payload.Status)
	if !ok || !n.Config.Notify.Mode(cat).Enabled() {
		return nil
	}
	return n.pushTaskStatus(context.Background(), ev.TraceID, task, payload.Status)
}

func (n *Notifier) handleTaskCompletedEvent(ev protocol.Event) error {
	mode := n.Config.Notify.Mode(NotifyCategoryCompleted)
	if !mode.Enabled() {
		return nil
	}
	var payload protocol.TaskCompletedPayload
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		return fmt.Errorf("telegram gate: parse task.completed: %w", err)
	}
	if payload.TaskID == "" {
		return nil
	}
	task := n.lookupTask(ev.TraceID, payload.TaskID)
	task.Status = protocol.TaskStatusCompleted
	if payload.Summary != "" {
		task.Summary = payload.Summary
	}
	return n.pushTaskCompleted(context.Background(), ev.TraceID, task, payload, mode)
}

// trailScope resolves the experimental-scope verdict for one event's trail.
// An unresolvable scope is logged and reported as not-ok so the caller skips
// the side effect rather than treating unknown lineage as ordinary work.
func (n *Notifier) trailScope(traceID string) (trailview.Scope, bool) {
	scope, err := trailview.ResolveScope(n.Colony, traceID)
	if err != nil {
		logging.Component("gate.telegram.notify").Warn(
			"trail scope unresolved; notification skipped",
			logging.F("traceId", traceID),
			logging.F("error", err.Error()))
		return trailview.Scope{}, false
	}
	return scope, true
}

// experimentalNotificationLine marks a fork card without changing the ordinary
// event envelope or subject. The notification is an observation; delivery
// remains disabled by the review and publisher checks.
func experimentalNotificationLine(scope trailview.Scope) string {
	if !scope.Experimental {
		return ""
	}
	source := strings.TrimSpace(scope.ForkOf)
	if source == "" {
		source = "(source unavailable)"
	}
	return fmt.Sprintf("Experimental fork of %s; merge, push, and pull-request delivery are disabled.", source)
}

func (n *Notifier) lookupTask(traceID, taskID string) taskledger.TaskSnapshot {
	task := taskledger.TaskSnapshot{TaskID: taskID}
	if n.ledger == nil {
		return task
	}
	snap, err := n.ledger.Snapshot(traceID)
	if err != nil {
		return task
	}
	if t, ok := snap.Tasks[taskID]; ok {
		return t
	}
	return task
}

func (n *Notifier) pushInvite(ctx context.Context, invite homestate.InviteEntry) error {
	if invite.Status != protocol.InviteStatusPending {
		return nil
	}
	mode := n.Config.Notify.Mode(NotifyCategoryInvites)
	if !mode.Enabled() {
		return nil
	}
	key := inviteNotifyKey(invite.InviteID, string(invite.Status))
	if !n.state.ShouldNotify(key) {
		return nil
	}
	scope, ok := n.trailScope(invite.TraceID)
	if !ok {
		return nil
	}
	text := FormatInviteCard(n.Colony, n.ledger, invite)
	if line := experimentalNotificationLine(scope); line != "" {
		text += "\n" + line
	}
	keyboard := inviteActionKeyboard(invite.InviteID)
	return n.broadcast(text, keyboard, key, mode.Silent())
}

func (n *Notifier) pushTaskStatus(ctx context.Context, traceID string, task taskledger.TaskSnapshot, status protocol.TaskStatus) error {
	cat, ok := classifyTaskStatus(task, status)
	if !ok {
		return nil
	}
	mode := n.Config.Notify.Mode(cat)
	if !mode.Enabled() {
		return nil
	}
	key := taskNotifyKey(traceID, task.TaskID, string(status))
	if !n.state.ShouldNotify(key) {
		return nil
	}
	scope, ok := n.trailScope(traceID)
	if !ok {
		return nil
	}
	text := FormatTaskStatusCard(n.Colony, n.Config, n.ledger, traceID, task, status)
	if line := experimentalNotificationLine(scope); line != "" {
		text += "\n" + line
	}
	var keyboard tgbotapi.InlineKeyboardMarkup
	switch {
	case status == protocol.TaskStatusWaitingReview && taskledger.IsReviewGate(task):
		keyboard = proposalKeyboardForTask(traceID, task)
	}
	return n.broadcast(text, keyboard, key, mode.Silent())
}

func (n *Notifier) pushTaskCompleted(ctx context.Context, traceID string, task taskledger.TaskSnapshot, payload protocol.TaskCompletedPayload, mode NotifyMode) error {
	key := taskCompletedNotifyKey(traceID, task.TaskID)
	if !n.state.ShouldNotify(key) {
		return nil
	}
	scope, ok := n.trailScope(traceID)
	if !ok {
		return nil
	}
	text := FormatTaskCompletedCard(traceID, task, payload)
	if line := experimentalNotificationLine(scope); line != "" {
		text += "\n" + line
	}
	return n.broadcast(text, tgbotapi.InlineKeyboardMarkup{}, key, mode.Silent())
}

func (n *Notifier) broadcast(text string, keyboard tgbotapi.InlineKeyboardMarkup, dedupKey string, silent bool) error {
	for _, chatID := range n.Config.ChatIDs {
		msg := tgbotapi.NewMessage(chatID, text)
		msg.DisableNotification = silent
		if len(keyboard.InlineKeyboard) > 0 {
			msg.ReplyMarkup = keyboard
		}
		if _, err := n.Bot.Send(msg); err != nil {
			return err
		}
	}
	return n.state.MarkNotified(dedupKey)
}

// FormatTaskStatusCard renders a blocked/failed/waiting_review push card.
func FormatTaskStatusCard(ctx colony.Context, cfg Config, ledger taskledger.Ledger, traceID string, task taskledger.TaskSnapshot, status protocol.TaskStatus) string {
	title := taskTitle(task)
	lines := []string{
		fmt.Sprintf("Task %s", status),
		fmt.Sprintf("Trace: %s", traceID),
		fmt.Sprintf("Task: %s", task.TaskID),
	}
	if task.Bee != "" {
		lines = append(lines, fmt.Sprintf("Bee: %s", task.Bee))
	}
	lines = append(lines, fmt.Sprintf("Title: %s", truncateText(title, maxInviteTaskLen)))
	if summary := strings.TrimSpace(task.Summary); summary != "" && summary != title {
		lines = append(lines, fmt.Sprintf("Summary: %s", truncateText(summary, maxInviteTaskLen)))
	}
	if status == protocol.TaskStatusWaitingReview && taskledger.IsReviewGate(task) {
		lines = append(lines, proposalReviewLines(cfg, task)...)
		if pr, ok, err := homestate.FindPullRequest(ctx.Slug, traceID); err == nil && ok && strings.TrimSpace(pr.URL) != "" {
			lines = append(lines, fmt.Sprintf("Pull request: %s", pr.URL))
			if s := strings.TrimSpace(pr.State); s != "" && s != "open" {
				lines = append(lines, fmt.Sprintf("PR state: %s", s))
			}
		}
	}
	if status == protocol.TaskStatusBlocked || taskledger.IsEnergyBlockedTask(task) {
		lines = append(lines, honeyLine(ctx, ledger, traceID))
	}
	return strings.Join(lines, "\n")
}

// FormatTaskCompletedCard renders a task.completed push card.
func FormatTaskCompletedCard(traceID string, task taskledger.TaskSnapshot, payload protocol.TaskCompletedPayload) string {
	title := taskTitle(task)
	lines := []string{
		"Task completed",
		fmt.Sprintf("Trace: %s", traceID),
		fmt.Sprintf("Task: %s", task.TaskID),
	}
	if task.Bee != "" {
		lines = append(lines, fmt.Sprintf("Bee: %s", task.Bee))
	}
	lines = append(lines, fmt.Sprintf("Title: %s", truncateText(title, maxInviteTaskLen)))
	summary := strings.TrimSpace(payload.Summary)
	if summary == "" {
		summary = strings.TrimSpace(task.Summary)
	}
	if summary != "" && summary != title {
		lines = append(lines, fmt.Sprintf("Summary: %s", truncateText(summary, maxInviteTaskLen)))
	}
	if commit := strings.TrimSpace(payload.Commit); commit != "" {
		lines = append(lines, fmt.Sprintf("Commit: %s", truncateText(commit, maxInviteTaskLen)))
	}
	return strings.Join(lines, "\n")
}

// FormatPullRequestCard renders a published-PR status card.
func FormatPullRequestCard(pr homestate.PullRequestEntry) string {
	state := strings.TrimSpace(pr.State)
	if state == "" {
		state = "open"
	}
	lines := []string{
		"Pull request " + state,
		fmt.Sprintf("Trace: %s", pr.TraceID),
	}
	if pr.Number > 0 {
		lines = append(lines, fmt.Sprintf("Number: %d", pr.Number))
	}
	if strings.TrimSpace(pr.URL) != "" {
		lines = append(lines, fmt.Sprintf("URL: %s", pr.URL))
	}
	return strings.Join(lines, "\n")
}

func taskTitle(task taskledger.TaskSnapshot) string {
	if t := strings.TrimSpace(task.Title); t != "" {
		return t
	}
	return task.TaskID
}

func GateConsumerName(slug string) string {
	return "paseka-gate-telegram-" + slugSanitize(slug)
}

func slugSanitize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune('_')
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "colony"
	}
	return out
}
