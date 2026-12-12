package tui

import (
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"late/internal/config"
)

// The turn-end hook is a plain lifecycle callback: Model.TurnEndHook runs when
// the last busy agent goes idle. Update returns it inside a tea.Cmd batched
// with the model's own commands, so the tests below run every member of that
// batch, exactly as bubbletea does, to observe the call.

// runBatchCmd executes a cmd returned by Update, fanning out a batched command
// the way bubbletea does. The turn-end hook fires inside that batch, so driving
// Update alone would never invoke it.
func runBatchCmd(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return
	}
	if batch, ok := cmd().(tea.BatchMsg); ok {
		for _, member := range batch {
			member()
		}
	}
}

func TestUpdateFiresTurnEndHookOncePerTurn(t *testing.T) {
	m := NewModel(&mockOrchestrator{}, nil, &config.Config{})
	m.SetSize(120, 30)
	calls := 0
	m.TurnEndHook = func() { calls++ }

	s := m.GetAgentState(m.Focused.ID())
	s.State = StateThinking
	updated, cmd := m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)
	if calls != 0 {
		t.Fatalf("hook fired %d times while an agent is still busy, want 0", calls)
	}

	s.State = StateIdle
	updated, cmd = m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)
	if calls != 1 {
		t.Fatalf("hook fired %d times once every agent is idle, want 1", calls)
	}

	// Nothing changed since the last update, so this is not a new turn end.
	updated, cmd = m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)
	if calls != 1 {
		t.Fatalf("hook fired again on a non-edge update, %d calls total, want 1", calls)
	}
}

// With no hook installed the turn end is a no-op: the command it returns must
// still be safe to run.
func TestUpdateDoesNotFireTurnEndHookWhenHookNil(t *testing.T) {
	m := NewModel(&mockOrchestrator{}, nil, &config.Config{})
	m.SetSize(120, 30)

	s := m.GetAgentState(m.Focused.ID())
	s.State = StateThinking
	updated, cmd := m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)

	s.State = StateIdle
	updated, cmd = m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)
}

// The turn ends for every agent, root and subagents alike: a subagent still
// streaming keeps the turn open.
func TestUpdateTurnEndWaitsForSubagents(t *testing.T) {
	m := NewModel(&mockOrchestrator{}, nil, &config.Config{})
	m.SetSize(120, 30)
	calls := 0
	m.TurnEndHook = func() { calls++ }

	m.GetAgentState(m.Focused.ID()).State = StateIdle
	m.GetAgentState("coder-subagent-1").State = StateStreaming
	updated, cmd := m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)
	if calls != 0 {
		t.Fatalf("hook fired %d times while a subagent is still working, want 0", calls)
	}

	m.GetAgentState("coder-subagent-1").State = StateIdle
	updated, cmd = m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)
	if calls != 1 {
		t.Fatalf("hook fired %d times after the last subagent went idle, want 1", calls)
	}
}

// The hook is fire-and-forget background work, so it must not take ownership
// of the input area: no running action, no deferred status indicator.
func TestUpdateTurnEndDoesNotLockInput(t *testing.T) {
	m := NewModel(&mockOrchestrator{}, nil, &config.Config{})
	m.SetSize(120, 30)
	m.TurnEndHook = func() {}

	s := m.GetAgentState(m.Focused.ID())
	s.State = StateThinking
	updated, cmd := m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)

	s.State = StateIdle
	updated, cmd = m.Update(spinner.TickMsg{})
	m = updated.(Model)
	runBatchCmd(t, cmd)

	if m.RunningPluginAction != "" {
		t.Fatalf("turn end locked the input box: RunningPluginAction = %q", m.RunningPluginAction)
	}
	if !m.RunningPluginActionVisibleAfter.IsZero() {
		t.Fatalf("turn end armed the status indicator: %v", m.RunningPluginActionVisibleAfter)
	}
}
