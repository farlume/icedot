package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

const leaked = "好的，我来看看。\n\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"run_command\">\n<｜｜DSML｜｜ parameter name=\"command\" string=\"true\">ls -l && echo \"a<b\"</｜｜DSML｜｜ parameter>\n<｜｜DSML｜｜ parameter name=\"timeout\" string=\"false\">30</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n<｜｜DSML｜｜ invoke name=\"deliver_file\">\n<｜｜DSML｜｜ parameter name=\"path\" string=\"true\">out/a.zip</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"

func TestExtractDSML(t *testing.T) {
	text, calls := extractDSML(leaked)
	if text != "好的，我来看看。" {
		t.Fatalf("text %q", text)
	}
	if len(calls) != 2 || calls[0].Name != "run_command" || calls[1].Name != "deliver_file" || calls[0].ID == calls[1].ID {
		t.Fatalf("%+v", calls)
	}
	var a map[string]any
	json.Unmarshal([]byte(calls[0].Arguments), &a)
	if a["command"] != `ls -l && echo "a<b"` || a["timeout"] != float64(30) {
		t.Fatalf("%v", a)
	}
	// Single bars and the function_calls spelling work too.
	_, calls = extractDSML("<｜DSML｜function_calls>\n<｜DSML｜invoke name=\"x\">\n</｜DSML｜invoke>\n</｜DSML｜function_calls>")
	if len(calls) != 1 || calls[0].Arguments != "{}" {
		t.Fatalf("%+v", calls)
	}
	if text, calls := extractDSML("a < b"); text != "a < b" || calls != nil {
		t.Fatal("plain text changed")
	}
}

func TestDSMLFilterStopsStreaming(t *testing.T) {
	for _, size := range []int{1, 3, 7, 1000} {
		var got strings.Builder
		f := &dsmlFilter{out: func(s string) { got.WriteString(s) }}
		r := []rune(leaked)
		for i := 0; i < len(r); i += size {
			f.write(string(r[i:min(i+size, len(r))]))
		}
		f.flush()
		if strings.Contains(got.String(), "DSML") || !strings.HasPrefix(got.String(), "好的，我来看看。") {
			t.Fatalf("size %d: %q", size, got.String())
		}
	}
	var got strings.Builder
	f := &dsmlFilter{out: func(s string) { got.WriteString(s) }}
	for _, d := range []string{"if a ", "< b", " then"} {
		f.write(d)
	}
	f.flush()
	if got.String() != "if a < b then" {
		t.Fatalf("%q", got.String())
	}
}
