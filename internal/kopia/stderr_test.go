package kopia

import (
	"strings"
	"testing"
)

func TestStderrWriter(t *testing.T) {
	var got []string
	w := &stderrWriter{progress: func(s string) { got = append(got, s) }}
	// kopia redraws its progress line with \r; writes split anywhere
	for _, chunk := range []string{
		"\nNOTE: Kopia will perform quick maintenance of the repository automatically every 1h\nand full.\n\nSee https://kopia.io/docs/advanced/maintenance/ for more information.\n",
		"\r | 1 hashing, 2 hashed (3 B), 0 cached (0 B), uploaded 0 B, estimating...",
		"\r / 0 hashing, 5 hash", "ed (9 B), 0 cached (0 B), uploaded 9 B, estimated 10 B (90.0%) 1s left   ",
		"\n ! Error when processing \"x\": denied\n",
		"\r * 0 hashing, 6 hashed (10 B), 0 cached (0 B), uploaded 10 B, estimated 10 B (100.0%) 0s left\n",
		"ERROR boom",
	} {
		w.Write([]byte(chunk))
	}
	w.Write([]byte{'\n'})

	want := []string{
		"1 hashing, 2 hashed (3 B), 0 cached (0 B), uploaded 0 B, estimating...",
		"0 hashing, 5 hashed (9 B), 0 cached (0 B), uploaded 9 B, estimated 10 B (90.0%) 1s left",
		"0 hashing, 6 hashed (10 B), 0 cached (0 B), uploaded 10 B, estimated 10 B (100.0%) 0s left",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("progress:\n%q\nwant\n%q", got, want)
	}
	rest := strings.TrimSpace(maintenanceNote.ReplaceAllString(w.rest.String(), ""))
	if rest != "! Error when processing \"x\": denied\nERROR boom" {
		t.Errorf("rest = %q", rest)
	}
}
