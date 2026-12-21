// Package samepath tells whether two clean paths name the same file or folder.
package samepath

import (
	"os"
	"runtime"
	"strings"
)

// Is answers whether one and other are the same path. Windows takes a name in any case of its letters, unless the
// system says, of two that both exist, that they are not the same.
func Is(one, other string) bool {
	if one == other {
		return true
	}
	if runtime.GOOS != "windows" || !strings.EqualFold(one, other) {
		return false
	}
	first, err := os.Stat(one)
	second, errOfOther := os.Stat(other)
	return err != nil || errOfOther != nil || os.SameFile(first, second)
}
