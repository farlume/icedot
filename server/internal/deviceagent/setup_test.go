package deviceagent

import "testing"

func TestValidateGitCloneInputs(t *testing.T) {
	valid := [][2]string{
		{"https://github.com/nightlume/icedot.git", ""},
		{"https://github.com/nightlume/icedot.git", "main"},
		{"git@github.com:nightlume/icedot.git", "release/v0.2"},
	}
	for _, tc := range valid {
		if err := validateGitCloneInputs(tc[0], tc[1]); err != nil {
			t.Errorf("validateGitCloneInputs(%q, %q) unexpected error: %v", tc[0], tc[1], err)
		}
	}

	invalid := [][2]string{
		{"", ""},
		{"--upload-pack=sh", "main"},
		{"-o", "main"},
		{"https://github.com/a/b.git", "--upload-pack=sh"},
		{"https://github.com/a/b.git", "-c"},
		{"https://github.com/a/b.git\n--config=foo", "main"},
		{"https://github.com/a/b.git", "main\r\n--bad"},
	}
	for _, tc := range invalid {
		if err := validateGitCloneInputs(tc[0], tc[1]); err == nil {
			t.Errorf("validateGitCloneInputs(%q, %q) expected error, got nil", tc[0], tc[1])
		}
	}
}
