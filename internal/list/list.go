package list

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	reset  = "\033[0m"
	bold   = "\033[1m"
	dim    = "\033[2m"
	cyan   = "\033[36m"
	green  = "\033[32m"
	yellow = "\033[33m"
	red    = "\033[31m"
)

type keyEntry struct {
	name       string
	keyType    string
	hasPrivate bool
	modified   string
	comment    string
}

func ListKey() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("impossible de trouver le home: %w", err)
	}

	sshDir := filepath.Join(home, ".ssh")
	pubs, err := filepath.Glob(filepath.Join(sshDir, "*.pub"))
	if err != nil {
		return err
	}

	if len(pubs) == 0 {
		fmt.Printf("%sAucune clé SSH trouvée dans %s%s\n", yellow, sshDir, reset)
		return nil
	}

	entries := make([]keyEntry, 0, len(pubs))
	for _, p := range pubs {
		data, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("lecture de %s: %w", p, err)
		}

		// Format d'une ligne .pub : <type> <clé base64> <commentaire>
		fields := strings.Fields(string(data))
		keyType := "?"
		comment := ""
		if len(fields) > 0 {
			keyType = fields[0]
		}
		if len(fields) > 2 {
			comment = strings.Join(fields[2:], " ")
		}

		modified := "-"
		if info, err := os.Stat(p); err == nil {
			modified = info.ModTime().Format("2006-01-02")
		}

		privPath := strings.TrimSuffix(p, ".pub")
		_, privErr := os.Stat(privPath)

		entries = append(entries, keyEntry{
			name:       strings.TrimSuffix(filepath.Base(p), ".pub"),
			keyType:    keyType,
			hasPrivate: privErr == nil,
			modified:   modified,
			comment:    comment,
		})
	}

	headers := []string{"NOM", "TYPE", "PRIVÉE", "MODIFIÉE", "COMMENTAIRE"}
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}

	for _, e := range entries {
		commentText := e.comment
		if commentText == "" {
			commentText = "(aucun)"
		}
		vals := []string{e.name, e.keyType, "✓", e.modified, commentText}
		for i, v := range vals {
			if w := utf8.RuneCountInString(v); w > widths[i] {
				widths[i] = w
			}
		}
	}

	label := "clés"
	if len(entries) == 1 {
		label = "clé"
	}
	fmt.Printf("\n%sClés SSH%s %s(%d %s dans %s)%s\n", bold, reset, dim, len(entries), label, sshDir, reset)

	printBorder("╭", "┬", "╮", widths)
	fmt.Printf("%s│%s %s%s%s %s│%s %s%s%s %s│%s %s%s%s %s│%s %s%s%s %s│%s %s%s%s %s│%s\n",
		dim, reset, bold, padRight(headers[0], widths[0]), reset,
		dim, reset, bold, padRight(headers[1], widths[1]), reset,
		dim, reset, bold, padRight(headers[2], widths[2]), reset,
		dim, reset, bold, padRight(headers[3], widths[3]), reset,
		dim, reset, bold, padRight(headers[4], widths[4]), reset,
		dim, reset,
	)
	printBorder("├", "┼", "┤", widths)

	for _, e := range entries {
		privCell := green + center("✓", widths[2]) + reset
		if !e.hasPrivate {
			privCell = red + center("✗", widths[2]) + reset
		}

		commentCell := padRight(e.comment, widths[4])
		if e.comment == "" {
			commentCell = dim + padRight("(aucun)", widths[4]) + reset
		}

		fmt.Printf("%s│%s %s%s%s %s│%s %s%s%s %s│%s %s %s│%s %s%s%s %s│%s %s %s│%s\n",
			dim, reset, bold+cyan, padRight(e.name, widths[0]), reset,
			dim, reset, yellow, padRight(e.keyType, widths[1]), reset,
			dim, reset, privCell,
			dim, reset, dim, padRight(e.modified, widths[3]), reset,
			dim, reset, commentCell,
			dim, reset,
		)
	}

	printBorder("╰", "┴", "╯", widths)
	fmt.Printf("%sAstuce : gossh view -n <nom> pour voir une clé en détail%s\n\n", dim, reset)

	return nil
}

func printBorder(left, mid, right string, widths []int) {
	parts := make([]string, len(widths))
	for i, w := range widths {
		parts[i] = strings.Repeat("─", w+2)
	}
	fmt.Printf("%s%s%s%s%s\n", dim, left, strings.Join(parts, mid), right, reset)
}

func padRight(s string, width int) string {
	pad := width - utf8.RuneCountInString(s)
	if pad <= 0 {
		return s
	}
	return s + strings.Repeat(" ", pad)
}

func center(s string, width int) string {
	pad := width - utf8.RuneCountInString(s)
	if pad <= 0 {
		return s
	}
	left := pad / 2
	right := pad - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}
