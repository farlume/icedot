package files

import "testing"

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd": "passwd",
		`..\..\a.md`:       "a.md",
		"  报告.md ":         "报告.md",
		"a\x00b\".txt":     "ab.txt",
		"/":                "",
		"":                 "",
	}
	for in, want := range cases {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInlineOnlyForRasterImages(t *testing.T) {
	for _, mt := range []string{"text/html", "image/svg+xml", "text/markdown"} {
		if IsInline(mt) {
			t.Errorf("%s must be served as attachment", mt)
		}
	}
	if !IsInline("image/png") {
		t.Error("png should be inline")
	}
}
