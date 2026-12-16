package records_test

import "bytes"

func withWindowsLineEnds(text string) []byte {
	return bytes.ReplaceAll([]byte(text), []byte("\n"), []byte("\r\n"))
}
