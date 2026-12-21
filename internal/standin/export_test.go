package standin

import "strings"

// CallHere does in the process of the test what the program at path does when it is called with the arguments, up
// to where it would become another program.
func CallHere(path string, args ...string) (stdout, stderr string, status int, becomes string) {
	return CallHereWith("", path, args...)
}

// CallHereWith is CallHere for a call that has an input.
func CallHereWith(input, path string, args ...string) (stdout, stderr string, status int, becomes string) {
	var out, failure strings.Builder
	status = call(path, append([]string{path}, args...), &streams{stdin: strings.NewReader(input), stdout: &out, stderr: &failure},
		func(program string, _ []string) int {
			becomes = program
			return 0
		})
	return out.String(), failure.String(), status, becomes
}

// Variable is what Getenv answers on a system that takes the name of a variable in any case, or on one that does not.
var Variable = variable
