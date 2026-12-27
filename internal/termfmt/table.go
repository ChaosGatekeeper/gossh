package termfmt

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Dim    = "\033[2m"
	Cyan   = "\033[36m"
	Green  = "\033[32m"
	Yellow = "\033[33m"
	Red    = "\033[31m"
)

// PrintBorder affiche une bordure horizontale Unicode pour un tableau de largeurs données.
func PrintBorder(left, mid, right string, widths []int) {
	parts := make([]string, len(widths))
	for i, w := range widths {
		parts[i] = strings.Repeat("─", w+2)
	}
	fmt.Printf("%s%s%s%s%s\n", Dim, left, strings.Join(parts, mid), right, Reset)
}

// PadRight complète s avec des espaces à droite jusqu'à width caractères Unicode.
func PadRight(s string, width int) string {
	pad := width - utf8.RuneCountInString(s)
	if pad <= 0 {
		return s
	}
	return s + strings.Repeat(" ", pad)
}

// Center centre s dans une cellule de largeur width caractères Unicode.
func Center(s string, width int) string {
	pad := width - utf8.RuneCountInString(s)
	if pad <= 0 {
		return s
	}
	left := pad / 2
	right := pad - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}
