package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTripAndKeyFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "secret.key")
	b, err := Load("", file)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(file); st.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode %v", st.Mode())
	}
	sealed := b.Seal([]byte("hello"))
	b2, _ := Load("", file) // same key from the file
	if got, err := b2.Open(sealed); err != nil || string(got) != "hello" {
		t.Fatalf("%q %v", got, err)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := b2.Open(sealed); err == nil {
		t.Fatal("tampered value opened")
	}
}
