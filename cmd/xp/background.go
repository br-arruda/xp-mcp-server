package main

import (
	"errors"
	"image/color"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/muesli/cancelreader"
)

// backgroundOf is "dark" or "light", for the colors of a code, or nothing when it is not known: then a code has none.
// XP_STYLE forces it; COLORFGBG, which some terminals set, has the color of the background last.
func backgroundOf(environment func(string) string, ask func() (color.Color, error)) string {
	switch forced := environment("XP_STYLE"); forced {
	case "dark", "light":
		return forced
	case "none":
		return ""
	}
	fields := strings.Split(environment("COLORFGBG"), ";")
	if last, err := strconv.Atoi(fields[len(fields)-1]); err == nil && len(fields) > 1 {
		if last == 7 || last > 8 {
			return "light"
		}
		return "dark"
	}
	return ofBackground(ask())
}

func ofBackground(background color.Color, err error) string {
	switch {
	case err != nil || background == nil:
		return ""
	case isDark(background):
		return "dark"
	}
	return "light"
}

func isDark(background color.Color) bool {
	red, green, blue, _ := background.RGBA()
	return 0.2126*float64(red)+0.7152*float64(green)+0.0722*float64(blue) < 0.5*0xffff
}

// backgroundOfTheTerminal asks it only when a person reads and types there.
func backgroundOfTheTerminal(out io.Writer) string {
	file, isFile := fileOf(out).(*os.File)
	if !isFile || !isDeviceOfAPerson(os.Stdin) {
		return backgroundOf(os.Getenv, noQuestion)
	}
	return backgroundOf(os.Getenv, func() (color.Color, error) {
		state, err := term.MakeRaw(os.Stdin.Fd())
		if err != nil {
			return nil, err
		}
		defer term.Restore(os.Stdin.Fd(), state) //nolint:errcheck
		return askedBackground(os.Stdin, file, answerLimit)
	})
}

func noQuestion() (color.Color, error) { return nil, errors.New("the terminal is not asked") }

// The question is answered at once by a terminal at hand; lipgloss waits up to 2 s for one that is not.
const answerLimit = 200 * time.Millisecond

// askedBackground asks for the color of the background and for the attributes of the device, which every terminal
// answers: when that answer comes first, there is no other to wait for. What the terminal answers is read here, and
// so it is not left as typed text.
func askedBackground(in, out *os.File, limit time.Duration) (background color.Color, err error) {
	reader, err := cancelreader.NewReader(in)
	if err != nil {
		return nil, err
	}
	defer reader.Close() //nolint:errcheck
	timer := time.AfterFunc(limit, func() { reader.Cancel() })
	defer timer.Stop()
	if _, err := io.WriteString(out, ansi.RequestBackgroundColor+ansi.RequestPrimaryDeviceAttributes); err != nil {
		return nil, err
	}
	parser := ansi.GetParser()
	defer ansi.PutParser(parser)
	var sequence []byte
	var state byte
	read := make([]byte, 256)
	for {
		n, err := reader.Read(read)
		if err != nil {
			return background, err
		}
		for given := read[:n]; len(given) > 0; {
			part, _, width, next := ansi.DecodeSequence(given, state, parser)
			sequence, state, given = append(sequence, part...), next, given[width:]
			if state != ansi.NormalState {
				continue
			}
			switch {
			case ansi.HasOscPrefix(string(sequence)) && parser.Command() == 11:
				if _, value, found := strings.Cut(string(parser.Data()), ";"); found {
					background = ansi.XParseColor(value)
				}
			case ansi.HasCsiPrefix(string(sequence)) && parser.Command() == ansi.Command('?', 0, 'c'):
				return background, nil
			}
			sequence = sequence[:0]
		}
	}
}

// codeStyles are the styles of chroma whose colors are read best on each background, by their contrast, with no
// background of their own: the one of the terminal stays.
var codeStyles = map[string]*chroma.Style{"dark": withNoBackground("modus-vivendi"), "light": withNoBackground("modus-operandi")}

func withNoBackground(name string) *chroma.Style {
	style, err := styles.Get(name).Builder().Transform(func(entry chroma.StyleEntry) chroma.StyleEntry {
		entry.Background = 0
		return entry
	}).Build()
	if err != nil {
		panic(err)
	}
	return style
}

// colored is a code with the colors of its language, in lines that each end their colors.
func colored(code, language, background string) []string {
	lexer := lexers.Get(language)
	if lexer == nil {
		lexer = lexers.Analyse(code)
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lines := strings.Split(strings.TrimSuffix(code, "\n"), "\n")
	tokens, err := chroma.Coalesce(lexer).Tokenise(nil, code)
	if err != nil {
		return lines
	}
	var shown strings.Builder
	if formatters.TTY256.Format(&shown, codeStyles[background], tokens) != nil {
		return lines
	}
	var whole strings.Builder
	writer := lipgloss.NewWrapWriter(&whole)
	_, _ = writer.Write([]byte(strings.TrimSuffix(shown.String(), "\n")))
	_ = writer.Close()
	return strings.Split(whole.String(), "\n")
}
