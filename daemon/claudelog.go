package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// claudeLog turns Claude's --output-format stream-json into readable log lines, so the run log
// shows what the agent is doing while it works (text, tool calls, errors) instead of nothing
// until it ends. Lines that are not JSON are passed through unchanged.
type claudeLog struct {
	w   io.Writer
	buf []byte
}

func newClaudeLog(w io.Writer) io.Writer { return &claudeLog{w: w} }

func (c *claudeLog) Write(p []byte) (int, error) {
	c.buf = append(c.buf, p...)
	for {
		i := bytes.IndexByte(c.buf, '\n')
		if i < 0 {
			break
		}
		c.line(c.buf[:i])
		c.buf = append(c.buf[:0], c.buf[i+1:]...)
	}
	return len(p), nil
}

// Flush writes a last line that had no newline.
func (c *claudeLog) Flush() {
	if len(c.buf) > 0 {
		c.line(c.buf)
		c.buf = nil
	}
}

type claudeEvent struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Model   string `json:"model"`
	Message struct {
		Content []struct {
			Type    string          `json:"type"`
			Text    string          `json:"text"`
			Name    string          `json:"name"`
			Input   json.RawMessage `json:"input"`
			IsError bool            `json:"is_error"`
			Content json.RawMessage `json:"content"`
		} `json:"content"`
	} `json:"message"`
	Result     string  `json:"result"`
	NumTurns   int     `json:"num_turns"`
	DurationMs int64   `json:"duration_ms"`
	CostUSD    float64 `json:"total_cost_usd"`
}

func (c *claudeLog) line(b []byte) {
	if len(bytes.TrimSpace(b)) == 0 {
		return
	}
	var ev claudeEvent
	if b[0] != '{' || json.Unmarshal(b, &ev) != nil {
		fmt.Fprintf(c.w, "%s\n", b)
		return
	}
	ts := time.Now().Format("15:04:05")
	switch ev.Type {
	case "system":
		if ev.Subtype == "init" {
			fmt.Fprintf(c.w, "%s  session started (%s)\n", ts, ev.Model)
		}
	case "assistant":
		for _, part := range ev.Message.Content {
			switch part.Type {
			case "text":
				if t := strings.TrimSpace(part.Text); t != "" {
					fmt.Fprintf(c.w, "%s  %s\n", ts, t)
				}
			case "tool_use":
				fmt.Fprintf(c.w, "%s  → %s %s\n", ts, part.Name, toolSummary(part.Input))
			}
		}
	case "user":
		for _, part := range ev.Message.Content {
			if part.Type == "tool_result" && part.IsError {
				fmt.Fprintf(c.w, "%s    ✗ %s\n", ts, oneLine(toolResultText(part.Content), 300))
			}
		}
	case "result":
		fmt.Fprintf(c.w, "%s  ── %s: %d turns, %s, $%.2f\n", ts, ev.Subtype, ev.NumTurns,
			(time.Duration(ev.DurationMs) * time.Millisecond).Round(time.Second), ev.CostUSD)
		if t := strings.TrimSpace(ev.Result); t != "" {
			fmt.Fprintf(c.w, "%s\n", t)
		}
	}
}

// toolSummary picks the most telling input field of a tool call (file, command, pattern …).
func toolSummary(raw json.RawMessage) string {
	var in map[string]any
	if json.Unmarshal(raw, &in) != nil {
		return ""
	}
	for _, k := range []string{"file_path", "path", "command", "pattern", "url", "query", "description", "prompt"} {
		if s, ok := in[k].(string); ok && s != "" {
			return oneLine(s, 200)
		}
	}
	return ""
}

// toolResultText reads a tool result, which is either a string or a list of text blocks.
func toolResultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(raw, &parts)
	out := []string{}
	for _, p := range parts {
		out = append(out, p.Text)
	}
	return strings.Join(out, " ")
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

// lockedWriter lets stdout and stderr, copied by separate goroutines, share one writer.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
