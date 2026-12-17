package gittest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Secret is what the gitleaks of FalsePreCommit finds, in a line where nothing allows it.
const Secret = "sesame-" + "1234"

// FalsePreCommit puts first in the PATH one that does, as the real one prints it, what the hooks of the records do: it
// refuses Secret, a private key and a new file of more than 500 KB, takes the spaces from the end of a line of markdown,
// and only complains of a COMPLAINT. Of the hooks that are not of xp, the first takes out TIDY and another refuses
// FOREIGN. It obeys SKIP, fail_fast and verbose, and the configuration of git, as the real one, and finds no Secret
// with one of gitleaks in the environment. With a file named broken in the folder answered nothing can run. Each call is a line of the file calls, with the files that it looked at, and so
// is each configuration of markdownlint beside one of them, which the real one would obey.
func FalsePreCommit(t *testing.T) (folder string) {
	t.Helper()
	folder = t.TempDir()
	script := `#!/bin/sh
if [ "$1" != run ]; then echo "$1" >> ` + folder + `/calls; exit 0; fi
if [ -e ` + folder + `/broken ]; then echo "An unexpected error has occurred: no network"; exit 3; fi
if [ ! -f .pre-commit-config.yaml ]; then echo "An error has occurred: no configuration"; exit 1; fi
result=0
staged=$(git diff --cached --name-only --no-renames --diff-filter=d)
echo "run $(echo $staged)" >> ` + folder + `/calls
[ ! -e ` + folder + `/meanwhile ] || sh ` + folder + `/meanwhile
hook() {
	case ",$SKIP," in *",$1,"*) echo "$1...Skipped"; return ;; esac
	out=
	$2
	if [ -n "$out" ]; then
		result=1
		printf '%s\n%s\n\n%s\n\n' "$1...Failed" "- hook id: $1
- exit code: 1" "$out"
		! grep -q 'fail_fast: true' .pre-commit-config.yaml || exit 1
	elif grep -q 'verbose: true' .pre-commit-config.yaml; then
		printf '%s\n%s\n' "$1...Passed" "- hook id: $1
- duration: 0.01s"
	else
		echo "$1...Passed"
	fi
}
rewrite() {
	sed "$1" "$file" > .git/fixed
	cmp -s .git/fixed "$file" || { cat .git/fixed > "$file"; out="Fixing $file"; }
}
tidy() { for file in $staged; do rewrite 's/TIDY//'; done; }
gitleaks() {
	[ -z "$GITLEAKS_CONFIG$GITLEAKS_CONFIG_TOML" ] || return
	for file in $staged; do
		added=$(git diff --cached -U0 -- "$file" | grep '^+' | grep '` + Secret + `' | grep -v gitleaks:allow)
		[ -z "$added" ] || out="$out
Finding:     $added
Fingerprint: $file:false-rule:$(grep -n '` + Secret + `' "$file" | grep -v gitleaks:allow | head -n 1 | cut -d: -f1)"
	done
}
keys() { for file in $staged; do ! grep -q 'BEGIN.*PRIVATE KEY' "$file" || out="Private key found: $file"; done; }
large() {
	for file in $(git diff --cached --name-only --no-renames --diff-filter=A); do
		size=$(($(wc -c < "$file") / 1024))
		[ $size -le 500 ] || out="$file ($size KB) exceeds 500 KB."
	done
}
foreign() { for file in $staged; do ! grep -q FOREIGN "$file" || out="$file is foreign"; done; }
spaces() { for file in $staged; do case "$file" in *.md) rewrite 's/ *$//' ;; esac; done; }
complain() {
	for file in $staged; do
		for end in .jsonc .json .yaml .yml .cjs .mjs -cli2.jsonc -cli2.yaml -cli2.cjs -cli2.mjs; do
			config=$(dirname "$file")/.markdownlint$end
			[ ! -f "$config" ] || echo "read $config" >> ` + folder + `/calls
		done
	done
	for file in $staged; do ! grep -q COMPLAINT "$file" || out="$file complains"; done
}
hook tidy-of-the-person tidy
grep -q 'complaints: first' .pre-commit-config.yaml && hook markdownlint-cli2 complain
hook gitleaks gitleaks
hook detect-private-key keys
hook check-added-large-files large
hook of-the-person foreign
hook trailing-whitespace spaces
hook markdownlint-cli2 complain
exit $result
`
	if err := errors.Join(os.WriteFile(filepath.Join(folder, "pre-commit"), []byte(script), 0o700), os.WriteFile(filepath.Join(folder, "calls"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder+":"+os.Getenv("PATH"))
	return folder
}

// AcceptHooks makes the host of IsolateFromTheUser one where the hooks of the records were accepted.
func AcceptHooks(t *testing.T) (preCommit string) {
	t.Helper()
	home := os.Getenv("HOME")
	config := filepath.Join(home, ".config", "xp", "config.toml")
	content, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	WriteFile(t, config, strings.Replace(string(content), "\"~/.local/share/xp\" = false", "\"~/.local/share/xp\" = true", 1))
	root := filepath.Join(home, ".local", "share", "xp")
	if hooks := filepath.Join(root, ".pre-commit-config.yaml"); !exists(hooks) {
		WriteFile(t, hooks, "repos: []\n")
	}
	AcceptHooksAsTheyAre(t, root)
	return FalsePreCommit(t)
}

func exists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

// AcceptHooksAsTheyAre leaves in the repository of the records what the yes of the person to its hooks leaves.
func AcceptHooksAsTheyAre(t *testing.T, root string) {
	t.Helper()
	accepted := filepath.Join(root, ".git", "xp-hooks")
	entries, err := os.ReadDir(root)
	if err = errors.Join(err, os.RemoveAll(accepted)); err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || entry.Name() == ".gitignore" {
			continue
		}
		content, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		WriteFile(t, filepath.Join(accepted, entry.Name()), string(content))
	}
}

// HookCalls answers the calls of FalsePreCommit since the last time.
func HookCalls(t *testing.T, folder string) []string {
	t.Helper()
	calls := filepath.Join(folder, "calls")
	content, err := os.ReadFile(calls)
	if err = errors.Join(err, os.WriteFile(calls, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	return strings.FieldsFunc(string(content), func(r rune) bool { return r == '\n' })
}
