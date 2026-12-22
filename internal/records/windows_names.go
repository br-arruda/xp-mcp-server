package records

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// The names of devices are those that the hook check-illegal-windows-names of pre-commit-hooks refuses, so that what
// xp creates and what the hooks of the records accept by hand are the same.
var deviceName = regexp.MustCompile(`(?i)^(CON|PRN|AUX|NUL|COM[0-9¹²³]|LPT[0-9¹²³])(\.|$)`)

// WindowsRefuses answers the rule of Windows that a name of a file or a folder breaks, in words, or nothing. A record
// with such a name cannot be checked out there, so xp creates none on any system.
func WindowsRefuses(name string) string {
	if at := strings.IndexAny(name, `<>:"/\|?*`); at >= 0 {
		return fmt.Sprintf("it has %q, which Windows does not allow in a name", name[at:at+1])
	}
	if strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 }) {
		return "it has a control character, which Windows does not allow in a name"
	}
	if strings.HasSuffix(name, ".") {
		return "it ends with a dot, which Windows does not allow"
	}
	if last := []rune(name); len(last) > 0 && unicode.IsSpace(last[len(last)-1]) {
		return "it ends with a space, which Windows does not allow"
	}
	if device := deviceName.FindStringSubmatch(name); device != nil {
		return fmt.Sprintf("it is %s, a name that Windows keeps for a device, also with an extension", strings.ToUpper(device[1]))
	}
	return ""
}
