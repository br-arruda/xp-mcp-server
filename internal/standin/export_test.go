package standin

import "strings"

// CallHere does in the process of the test what the program at path does when it is called with the arguments, up
// to where it would end or become another program.
func CallHere(path string, args ...string) (stdout, stderr string, status int, becomes string) {
	var out, failure strings.Builder
	status, becomes = play(path, append([]string{path}, args...), &out, &failure)
	return out.String(), failure.String(), status, becomes
}
