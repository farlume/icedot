package llm

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// DeepSeek models sometimes write their tool calls into the reply text in
// their internal markup instead of returning them as tool_calls, e.g.
//
//	<｜DSML｜function_calls>
//	<｜DSML｜invoke name="run_command">
//	<｜DSML｜parameter name="command" string="true">ls</｜DSML｜parameter>
//	</｜DSML｜invoke>
//	</｜DSML｜function_calls>
//
// (the bars are U+FF5C, sometimes doubled, and the tag words vary a little).
// We turn such markup back into real tool calls and keep it out of the text.

const (
	dsmlOpen  = `<\s*[｜|]+\s*DSML\s*[｜|]+\s*`
	dsmlClose = `<\s*/\s*[｜|]+\s*DSML\s*[｜|]+\s*`
)

var (
	dsmlStart  = regexp.MustCompile(`<\s*[｜|]+\s*DSML\s*[｜|]+`)
	dsmlInvoke = regexp.MustCompile(`(?s)` + dsmlOpen + `invoke\s+name="([^"]+)"\s*>(.*?)` + dsmlClose + `invoke\s*>`)
	dsmlParam  = regexp.MustCompile(`(?s)` + dsmlOpen + `parameter\s+name="([^"]+)"([^>]*)>(.*?)` + dsmlClose + `parameter\s*>`)
)

// dsmlIndex returns where DSML markup starts in s, or -1.
func dsmlIndex(s string) int {
	if loc := dsmlStart.FindStringIndex(s); loc != nil {
		return loc[0]
	}
	return -1
}

// extractDSML splits text into the prose before any DSML markup and the tool
// calls the markup describes.
func extractDSML(text string) (string, []ToolCall) {
	i := dsmlIndex(text)
	if i < 0 {
		return text, nil
	}
	markup := text[i:]
	var calls []ToolCall
	for n, m := range dsmlInvoke.FindAllStringSubmatch(markup, -1) {
		args := map[string]any{}
		for _, p := range dsmlParam.FindAllStringSubmatch(m[2], -1) {
			name, attrs, val := p[1], p[2], p[3]
			if strings.Contains(attrs, `string="false"`) {
				var v any
				if json.Unmarshal([]byte(strings.TrimSpace(val)), &v) == nil {
					args[name] = v
					continue
				}
			}
			args[name] = val
		}
		b, _ := json.Marshal(args)
		calls = append(calls, ToolCall{ID: fmt.Sprintf("call_dsml_%x_%d", time.Now().UnixNano(), n), Name: m[1], Arguments: string(b)})
	}
	return strings.TrimRight(text[:i], " \t\r\n"), calls
}

// dsmlFilter forwards streamed text but stops at DSML markup, holding back a
// trailing "<…" that might be its beginning until it is decided.
type dsmlFilter struct {
	out     func(string)
	buf     strings.Builder
	sent    int
	stopped bool
}

func (f *dsmlFilter) write(d string) {
	f.buf.WriteString(d)
	if f.stopped || f.out == nil {
		return
	}
	s := f.buf.String()
	if i := dsmlIndex(s[f.sent:]); i >= 0 {
		f.stopped = true
		if pre := s[f.sent : f.sent+i]; pre != "" {
			f.out(pre)
		}
		return
	}
	end := len(s)
	if j := strings.LastIndex(s[f.sent:], "<"); j >= 0 && len(s)-(f.sent+j) < 24 && !strings.Contains(s[f.sent+j:], ">") {
		end = f.sent + j // could still become a DSML tag
	}
	if end > f.sent {
		f.out(s[f.sent:end])
		f.sent = end
	}
}

// flush sends whatever was held back (when the stream ended without markup).
func (f *dsmlFilter) flush() {
	if f.stopped || f.out == nil {
		return
	}
	if s := f.buf.String(); f.sent < len(s) {
		f.out(s[f.sent:])
		f.sent = len(s)
	}
}
