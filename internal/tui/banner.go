package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// blockFont matches the clean 3-line solid half-block font from the Neovim dashboard.
var blockFont = map[rune][3]string{
	'A': {"▄▀█", "█▀█", "▀ ▀"},
	'B': {"█▀▄", "█▀▄", "▀▀ "},
	'C': {"█▀▀", "█  ", "▀▀▀"},
	'D': {"█▀▄", "█ █", "▀▀ "},
	'E': {"█▀▀", "█▀▀", "▀▀▀"},
	'F': {"█▀▀", "█▀▀", "▀  "},
	'G': {"█▀▀", "█▄█", "▀▀▀"},
	'H': {"█ █", "█▀█", "▀ ▀"},
	'I': {"█", "█", "▀"},
	'J': {"  █", "  █", "▀▀ "},
	'K': {"█ █", "█▀▄", "▀ ▀"},
	'L': {"█  ", "█  ", "▀▀▀"},
	'M': {"█▄ ▄█", "█ ▀ █", "▀   ▀"},
	'N': {"█▄ █", "█ ▀█", "▀  ▀"},
	'O': {"█▀█", "█ █", "▀▀▀"},
	'P': {"█▀█", "█▀▀", "▀  "},
	'Q': {"█▀█", "█▄█", "  ▀"},
	'R': {"█▀█", "█▀▄", "▀ ▀"},
	'S': {"█▀▀", "▀▀█", "▀▀▀"},
	'T': {"▀█▀", " █ ", " ▀ "},
	'U': {"█ █", "█ █", "▀▀▀"},
	'V': {"█ █", "█ █", " ▀ "},
	'W': {"█   █", "█ █ █", " ▀ ▀ "},
	'X': {"█ █", " █ ", "▀ ▀"},
	'Y': {"█ █", " █ ", " ▀ "},
	'Z': {"▀▀█", " █ ", "▀▀▀"},
	'0': {"█▀█", "█ █", "▀▀▀"},
	'1': {"▄█ ", " █ ", "▀▀▀"},
	'2': {"▀▀█", "▄▀▀", "▀▀▀"},
	'3': {"▀▀█", " ▀█", "▀▀▀"},
	'4': {"█ █", "▀▀█", "  ▀"},
	'5': {"█▀▀", "▀▀█", "▀▀▀"},
	'6': {"█▀▀", "█▀█", "▀▀▀"},
	'7': {"▀▀█", "  █", "  ▀"},
	'8': {"█▀█", "█▀█", "▀▀▀"},
	'9': {"█▀█", "▀▀█", "▀▀▀"},
	'/': {" ▄▀", "▄▀ ", "▀  "},
	'-': {"   ", "▀▀▀", "   "},
	'_': {"   ", "   ", "▀▀▀"},
	'.': {" ", " ", "▀"},
	' ': {"  ", "  ", "  "},
}

// banner draws label in the block font, or returns nil when it is wider than maxWidth.
func banner(label string, maxWidth int) []string {
	rows := make([][]string, 3)
	for _, ch := range strings.ToUpper(label) {
		glyph, ok := blockFont[ch]
		if !ok {
			glyph = blockFont[' ']
		}
		for i := range rows {
			rows[i] = append(rows[i], glyph[i])
		}
	}
	out := make([]string, 3)
	for i := range rows {
		out[i] = strings.Join(rows[i], " ")
		if lipgloss.Width(out[i]) > maxWidth {
			return nil
		}
	}
	return out
}
