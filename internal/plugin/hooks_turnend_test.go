package plugin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// onTurnEnd is an observational lifecycle hook. It fires once per completed
// user turn, receives an empty JSON object on stdin (like onSessionStart),
// and its stdout is read and discarded — unlike onToolCall/onToolResult it
// neither mutates anything nor honours a "blocked" veto. A failing script is
// reported through the diagnostics sink and the chain continues.

// TestCallOnTurnEndHooks_EmptyJSONStdin pins the payload contract: the hook
// script receives exactly "{}" on stdin.
func TestCallOnTurnEndHooks_EmptyJSONStdin(t *testing.T) {
	pm := NewPluginManager(t.TempDir())
	pluginDir := t.TempDir()
	capture := filepath.Join(pluginDir, "stdin.txt")
	writeExecutableShell(t, filepath.Join(pluginDir, "turn.sh"), "cat > "+capture)

	mf := &LateManifest{Hooks: &LateHooksManifest{OnTurnEnd: []string{"turn.sh"}}}
	p := writeTestPlugin(t, pluginDir, "turn-plugin", mf)
	p.Path = pluginDir
	p.Enabled = true
	pm.Add(p)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pm.CallOnTurnEndHooks(ctx)

	got, err := os.ReadFile(capture)
	if err != nil {
		t.Fatalf("read capture: %v", err)
	}
	if string(got) != "{}" {
		t.Errorf("hook stdin = %q, want %q", got, "{}")
	}
}

// TestCallOnTurnEndHooks_NoHooks: an empty manager is a no-op.
func TestCallOnTurnEndHooks_NoHooks(t *testing.T) {
	pm := NewPluginManager(t.TempDir())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pm.CallOnTurnEndHooks(ctx)
}

// TestCallOnTurnEndHooks_IgnoresVetoString pins that stdout is discarded:
// "blocked" — which onToolCall/onToolResult treat as a veto — has no effect
// here, and the following script still runs.
func TestCallOnTurnEndHooks_IgnoresVetoString(t *testing.T) {
	pm := NewPluginManager(t.TempDir())
	pluginDir := t.TempDir()
	marker := filepath.Join(pluginDir, "marker.txt")
	writeExecutableShell(t, filepath.Join(pluginDir, "veto.sh"), "echo blocked")
	writeExecutableShell(t, filepath.Join(pluginDir, "mark.sh"), "touch "+marker)

	mf := &LateManifest{Hooks: &LateHooksManifest{OnTurnEnd: []string{"veto.sh", "mark.sh"}}}
	p := writeTestPlugin(t, pluginDir, "veto-plugin", mf)
	p.Path = pluginDir
	p.Enabled = true
	pm.Add(p)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pm.CallOnTurnEndHooks(ctx)

	if _, err := os.Stat(marker); err != nil {
		t.Errorf("second hook never ran, so veto semantics leaked into onTurnEnd: %v", err)
	}
}

// TestCallOnTurnEndHooks_ContinuesAfterHookError: a script that exits
// non-zero is reported and skipped; the remaining scripts still run.
func TestCallOnTurnEndHooks_ContinuesAfterHookError(t *testing.T) {
	pm := NewPluginManager(t.TempDir())
	pluginDir := t.TempDir()
	marker := filepath.Join(pluginDir, "marker.txt")
	writeExecutableShell(t, filepath.Join(pluginDir, "failing.sh"), "exit 1")
	writeExecutableShell(t, filepath.Join(pluginDir, "mark.sh"), "touch "+marker)

	mf := &LateManifest{Hooks: &LateHooksManifest{OnTurnEnd: []string{"failing.sh", "mark.sh"}}}
	p := writeTestPlugin(t, pluginDir, "error-plugin", mf)
	p.Path = pluginDir
	p.Enabled = true
	pm.Add(p)

	var reportedLines []string
	pm.SetDiagnostics(func(msg string) { reportedLines = append(reportedLines, msg) })
	defer pm.SetDiagnostics(nil)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pm.CallOnTurnEndHooks(ctx)

	if _, err := os.Stat(marker); err != nil {
		t.Errorf("chain stopped at the failing hook: %v", err)
	}

	isTurnEndReported := false
	for _, msg := range reportedLines {
		if strings.Contains(msg, "onTurnEnd") {
			isTurnEndReported = true
		}
	}
	if !isTurnEndReported {
		t.Errorf("expected a diagnostics line mentioning onTurnEnd, got %q", reportedLines)
	}
}

// TestHasTurnEndHooks: the startup probe reflects declared hooks and skips
// disabled plugins.
func TestHasTurnEndHooks(t *testing.T) {
	pm := NewPluginManager(t.TempDir())
	if pm.HasTurnEndHooks() {
		t.Errorf("HasTurnEndHooks on an empty manager = true, want false")
	}

	pluginDir := t.TempDir()
	mf := &LateManifest{Hooks: &LateHooksManifest{OnTurnEnd: []string{"turn.sh"}}}
	p := writeTestPlugin(t, pluginDir, "turn-hooks", mf)
	p.Enabled = true
	pm.Add(p)

	if !pm.HasTurnEndHooks() {
		t.Errorf("HasTurnEndHooks with a declared onTurnEnd hook = false, want true")
	}

	p.Enabled = false
	if pm.HasTurnEndHooks() {
		t.Errorf("HasTurnEndHooks with the plugin disabled = true, want false")
	}
}
