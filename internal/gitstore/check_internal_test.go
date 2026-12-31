package gitstore

import (
	"testing"
)

// pre-commit hands on what a hook printed as it is, and a hook in Python ends each line with CRLF on Windows.
func TestWhatAHookSaysWithTheLineEndsOfWindowsNamesTheSameFilesAsWithThoseOfLinux(t *testing.T) {
	story, other := "acme/repo/sample/stories/S001.md", "acme/repo/sample/stories/S002.md"
	said := "detect private key...Failed\n- hook id: detect-private-key\n- exit code: 1\n\n" +
		"Private key found: " + story + "\r\nPrivate key found: " + other + "\r\n\n" +
		"check for added large files...Failed\n- hook id: check-added-large-files\n- exit code: 1\n\n" +
		"big.bin (600 KB) exceeds 500 KB.\r\nbigger.bin (700 KB) exceeds 500 KB.\r\n\n"
	key := content{mode: "100644", text: []byte("a\n-----BEGIN " + "PRIVATE KEY-----\n")}
	files := []checked{{file: story, after: key}, {file: other, after: key}}

	refused, isRefused := refusedBy(failuresIn(said), files).(Refused)

	if !isRefused || refused.Others != "" {
		t.Fatalf("what was refused is %+v, want nothing that xp could not read", refused)
	}
	var told []string
	for _, found := range refused.Found {
		told = append(told, found.Error())
	}
	for n, want := range []string{story + ":2: ", other + ":2: ", "big.bin: ", "bigger.bin: "} {
		if n >= len(told) || len(told[n]) < len(want) || told[n][:len(want)] != want {
			t.Errorf("the refusals are %q, want the one at %d to start with %q", told, n, want)
		}
	}
}
