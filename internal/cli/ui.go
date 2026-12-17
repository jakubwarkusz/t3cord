// Package cli implements the t3cord command-line interface and terminal UI.
package cli

import (
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// RepoURL is the public GitHub repository URL.
	RepoURL = "https://github.com/jakubwarkusz/t3cord"
	// IssuesURL is the public GitHub issues URL.
	IssuesURL = "https://github.com/jakubwarkusz/t3cord/issues"
)

var ansiRe = regexp.MustCompile(`\x1b(?:\[[0-9;]*[a-zA-Z]|\][^\x07]*\x07)`)

type styler struct {
	color bool
}

func newStyler() styler {
	return styler{
		color: isTerminal(os.Stdout) && os.Getenv("NO_COLOR") == "",
	}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func (s styler) wrap(code, text string) string {
	if !s.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s styler) bold(text string) string   { return s.wrap("1", text) }
func (s styler) dim(text string) string    { return s.wrap("2", text) }
func (s styler) green(text string) string  { return s.wrap("32", text) }
func (s styler) yellow(text string) string { return s.wrap("33", text) }
func (s styler) red(text string) string    { return s.wrap("31", text) }
func (s styler) cyan(text string) string   { return s.wrap("36", text) }

func (s styler) ok(text string) string   { return s.green("✓") + " " + text }
func (s styler) warn(text string) string { return s.yellow("!") + " " + text }
func (s styler) fail(text string) string { return s.red("×") + " " + text }

func (s styler) link(label, url string) string {
	if !s.color {
		return url
	}
	return "\x1b]8;;" + url + "\x07" + s.dim(label) + "\x1b]8;;\x07"
}

func visibleLen(text string) int {
	return utf8.RuneCountInString(ansiRe.ReplaceAllString(text, ""))
}

func (s styler) renderBox(title string, lines []string) string {
	cleanTitle := ansiRe.ReplaceAllString(title, "")
	contentWidth := max(utf8.RuneCountInString(cleanTitle)+4, 36)
	for _, line := range lines {
		if n := visibleLen(line); n > contentWidth {
			contentWidth = n
		}
	}

	innerWidth := contentWidth + 2
	topFill := max(innerWidth-utf8.RuneCountInString(cleanTitle)-3, 0)
	top := s.dim("╭─") + " " + s.bold(title) + " " + s.dim(strings.Repeat("─", topFill)+"╮")
	bottom := s.dim("╰" + strings.Repeat("─", innerWidth) + "╯")

	out := make([]string, 0, len(lines)+2)
	out = append(out, top)
	for _, line := range lines {
		pad := max(contentWidth-visibleLen(line), 0)
		out = append(out, s.dim("│")+" "+line+strings.Repeat(" ", pad)+" "+s.dim("│"))
	}
	out = append(out, bottom)
	return strings.Join(out, "\n")
}

func (s styler) formatRow(label, value string, width int) string {
	pad := max(width-utf8.RuneCountInString(label), 0)
	return "  " + s.dim(label+strings.Repeat(" ", pad)) + " " + value
}
