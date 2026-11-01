package cobrahelptree

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// wrapProse wraps free text such as long descriptions, usage lines and examples.
// Each line keeps its own leading indentation, and its continuation lines take
// the same indentation. A width of zero or less returns text unchanged, which is
// what a non-terminal stdout reports.
func wrapProse(text string, width int) string {
	if width <= 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		indent, body := splitIndent(strings.TrimRight(expandTabs(line), " "))
		lines[i] = strings.Join(wrapWords(indent, body, indent, width), "\n")
	}
	return strings.Join(lines, "\n")
}

// wrapWords breaks text between words so that lines fit width cells. The first
// line starts with first and every later line with cont, both of which count
// toward the width. Spaces inside a line survive, so an aligned example keeps its
// shape. A word wider than the room left stays whole on its own line, since
// breaking inside it would change what it says.
//
// A width of zero or less returns everything on one line.
func wrapWords(first, text, cont string, width int) []string {
	if width <= 0 {
		return []string{first + text}
	}

	var lines []string
	line := first
	// A first line opened by a label can give up its first word, leaving the label
	// alone on its line. Bare indentation cannot: the word would only move down.
	isEmpty := first == cont || strings.TrimSpace(first) == ""
	for _, w := range splitWords(text) {
		cells := runewidth.StringWidth(line) + runewidth.StringWidth(w.gap) + runewidth.StringWidth(w.word)
		if !isEmpty && cells > width {
			lines = append(lines, line)
			line = cont
			isEmpty = true
		}
		if !isEmpty {
			line += w.gap
		}
		line += w.word
		isEmpty = false
	}
	return append(lines, line)
}

// spacedWord is one word of a line and the spaces that came before it.
type spacedWord struct {
	gap  string
	word string
}

// splitWords splits text at runs of spaces, keeping each run with the word after
// it. strings.Fields would collapse them, flattening aligned examples.
func splitWords(text string) []spacedWord {
	var words []spacedWord
	for text != "" {
		rest := strings.TrimLeft(text, " ")
		gap := text[:len(text)-len(rest)]
		end := strings.IndexByte(rest, ' ')
		if end < 0 {
			end = len(rest)
		}
		words = append(words, spacedWord{gap: gap, word: rest[:end]})
		text = rest[end:]
	}
	return words
}

// splitIndent separates a line's leading spaces from the rest of it.
func splitIndent(line string) (indent, body string) {
	body = strings.TrimLeft(line, " ")
	return line[:len(line)-len(body)], body
}

// trimTrailingSpace removes the spaces a caller's text left at the end of a line,
// where they are invisible to a reader but not to a diff.
func trimTrailingSpace(screen string) string {
	lines := strings.Split(screen, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

const tabStop = 8

func expandTabs(line string) string {
	var sb strings.Builder
	for _, r := range line {
		if r == '\t' {
			padding := tabStop - runewidth.StringWidth(sb.String())%tabStop
			sb.WriteString(strings.Repeat(" ", padding))
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
