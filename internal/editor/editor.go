// Package editor finds the editor that the person named and starts it on a file, with no shell between them.
package editor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/tree"
)

// Editor is a program, and the arguments that go before the path of the file.
type Editor struct {
	Program string
	Args    []string
	// from is where the person named it, namedIn the same with what they wrote there, and otherwise how they name it
	// elsewhere.
	from, namedIn, otherwise string
}

// ErrNone is of a host where the person named no editor.
var ErrNone = errors.New("there is no editor to open")

// Choose answers the editor of the configuration, or else the one of VISUAL, or else the one of EDITOR, as git and
// chezmoi read them. configFile is where the configuration is, to tell the person how to name one there.
func Choose(configured Editor, configFile string) (Editor, error) {
	inTheConfiguration := "name the editor with command and args in the table [editor] of " + configFile
	if configured.Program != "" {
		configured.from = "the table [editor] of " + configFile
		configured.namedIn = configured.from
		return configured, nil
	}
	// A blank value is as one that is not set, as git takes it.
	variable := "VISUAL"
	value := os.Getenv(variable)
	if strings.TrimSpace(value) == "" {
		variable = "EDITOR"
		value = os.Getenv(variable)
	}
	if strings.TrimSpace(value) == "" {
		return Editor{}, fmt.Errorf("%w; name one with command and args in the table [editor] of %s, or set VISUAL or EDITOR", ErrNone, configFile)
	}
	chosen := Editor{Program: value, from: variable, namedIn: fmt.Sprintf("%s=%q", variable, value),
		otherwise: "xp starts the first word of " + variable + " as a program, with no shell, so a $, a ~ or a | in it is not read; " +
			"set " + variable + " to a program and its arguments, or " + inTheConfiguration}
	if _, err := program.LookPath(value); err == nil {
		return chosen, nil
	}
	words, err := Split(value)
	if err != nil {
		// What cannot be split is shown as one word, as it was named.
		return Editor{Program: value, from: variable}, fmt.Errorf("%s is %q, and %w; correct it, or %s", variable, value, err, inTheConfiguration)
	}
	chosen.Program, chosen.Args = words[0], words[1:]
	return chosen, nil
}

// From is where the person named it: the table [editor] of the configuration, VISUAL or EDITOR.
func (e Editor) From() string { return e.from }

// Startable answers why the editor cannot be started, if it cannot, starting nothing.
func (e Editor) Startable() error {
	_, err := e.Command(context.Background(), "")
	return err
}

// Words are the program and its arguments, as the person named them.
func (e Editor) Words() []string { return append([]string{e.Program}, e.Args...) }

// Command starts the program itself on the file.
func (e Editor) Command(ctx context.Context, file string) (*exec.Cmd, error) {
	path, err := program.LookPath(e.Program)
	if err != nil {
		return nil, e.refusal(fmt.Sprintf("the editor %q of %s cannot be started: %v", e.Program, e.namedIn, err))
	}
	var cmd *exec.Cmd
	if isBatch(path) {
		if cmd, err = throughCmd(ctx, path, e.Args, file); err != nil {
			return nil, fmt.Errorf("%w; change %s", err, e.namedIn)
		}
	} else {
		cmd = exec.CommandContext(ctx, path, append(slices.Clone(e.Args), file)...)
	}
	tree.OutliveXP(cmd)
	return cmd, nil
}

func (e Editor) refusal(says string) error {
	if e.otherwise != "" {
		says += "; " + e.otherwise
	}
	return errors.New(says)
}

// Split takes a value such as the one of EDITOR as the words of a program and its arguments. Only spaces and quotes
// are read, so that a path of Windows keeps its \ and nothing of the value runs as a shell would run it.
func Split(value string) ([]string, error) {
	var words []string
	var word strings.Builder
	inWord, quote := false, rune(0)
	for _, char := range value {
		switch {
		case quote != 0 && char == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(char)
		case char == '"' || char == '\'':
			quote, inWord = char, true
		case char == ' ' || char == '\t':
			if inWord {
				words = append(words, word.String())
				word.Reset()
			}
			inWord = false
		default:
			word.WriteRune(char)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("it has a %c that is not closed", quote)
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, nil
}
