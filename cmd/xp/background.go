package main

import (
	"errors"
	"fmt"
	"image/color"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

// backgroundOf is "dark" or "light", for the colors of a code, or nothing when it is not known: then a code has none.
// XP_STYLE forces it; COLORFGBG, which some terminals set, has the color of the background last.
func backgroundOf(environment func(string) string, ask func() (color.Color, error)) (string, error) {
	switch forced := environment("XP_STYLE"); forced {
	case "dark", "light":
		return forced, nil
	case "none":
		return "", nil
	case "":
	default:
		return "", fmt.Errorf("XP_STYLE is %q; give dark, light or none", forced)
	}
	fields := strings.Split(environment("COLORFGBG"), ";")
	if last, err := strconv.Atoi(fields[len(fields)-1]); err == nil && len(fields) > 1 {
		if last == 7 || last > 8 {
			return "light", nil
		}
		return "dark", nil
	}
	return ofBackground(ask()), nil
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

// backgroundOfTheTerminal asks it only when a person reads and types there. Lipgloss asks also for the attributes of the
// device, which every terminal answers, and reads until that answer: what the terminal answers is not left as typed text.
func backgroundOfTheTerminal(out io.Writer) (string, error) {
	file, isFile := fileOf(out).(*os.File)
	if !isFile || !isDeviceOfAPerson(os.Stdin) {
		return backgroundWithNoQuestion()
	}
	return backgroundOf(os.Getenv, askedOn(runtime.GOOS, func() (color.Color, error) { return lipgloss.BackgroundColor(os.Stdin, file) }))
}

func backgroundWithNoQuestion() (string, error) {
	return backgroundOf(os.Getenv, askedOn(runtime.GOOS, noQuestion))
}

func noQuestion() (color.Color, error) { return nil, errors.New("the terminal is not asked") }

// askedOn leaves a console of Windows unasked, with the dark background that it has unless the person changed it: the
// one before the Terminal does not answer for its background, and one that answers nothing is waited for.
func askedOn(system string, ask func() (color.Color, error)) func() (color.Color, error) {
	if system == "windows" {
		return func() (color.Color, error) { return color.Black, nil }
	}
	return ask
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
