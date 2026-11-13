package main

import (
	"strings"
	"testing"
)

func TestClaudeLog(t *testing.T) {
	var out strings.Builder
	w := newClaudeLog(&out)
	stream := `{"type":"system","subtype":"hook_started","hook_name":"SessionStart"}
{"type":"system","subtype":"init","model":"claude-fable-5-2"}
{"type":"assistant","message":{"content":[{"type":"thinking","thinking":""},{"type":"tool_use","name":"Read","input":{"file_path":"/etc/hosts"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"127.0.0.1 localhost"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","is_error":true,"content":[{"type":"text","text":"File not found"}]}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"All done."}]}}
not json
{"type":"result","subtype":"success","num_turns":3,"duration_ms":65000,"total_cost_usd":0.5,"result":"Plan written."}`
	// Write in odd chunks, as a pipe would.
	for i := 0; i < len(stream); i += 7 {
		w.Write([]byte(stream[i:min(i+7, len(stream))]))
	}
	w.(*claudeLog).Flush()
	got := out.String()
	for _, want := range []string{
		"session started (claude-fable-5-2)",
		"→ Read /etc/hosts",
		"✗ File not found",
		"All done.",
		"not json",
		"── success: 3 turns, 1m5s, $0.50",
		"Plan written.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, bad := range []string{"hook_started", "127.0.0.1"} {
		if strings.Contains(got, bad) {
			t.Errorf("should skip %q:\n%s", bad, got)
		}
	}
}
