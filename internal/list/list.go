package list

import (
	"fmt"
	"gossh/internal/sshkeys"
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

func ListKey() error {
	keys, sshDir, err := sshkeys.ListAll()
	if err != nil {
		return err
	}

	if len(keys) == 0 {
		fmt.Printf("%sAucune clé SSH trouvée dans %s%s\n", yellow, sshDir, reset)
		return nil
	}

	headers := []string{"NOM", "TYPE", "PRIVÉE", "AGENT", "MODIFIÉE", "COMMENTAIRE"}
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}

	for _, k := range keys {
		commentText := k.Comment
		if commentText == "" {
			commentText = "(aucun)"
		}
		modified := k.ModTime.Format("2006-01-02")
		vals := []string{k.Name, k.Type, "✓", "✓", modified, commentText}
		for i, v := range vals {
			if w := utf8.RuneCountInString(v); w > widths[i] {
				widths[i] = w
			}
		}
	}

	label := "clés"
	if len(keys) == 1 {
		label = "clé"
	}
	fmt.Printf("\n%sClés SSH%s %s(%d %s dans %s)%s\n", bold, reset, dim, len(keys), label, sshDir, reset)

	printBorder("╭", "┬", "╮", widths)
	fmt.Printf("%s│%s", dim, reset)
	for i, h := range headers {
		fmt.Printf(" %s%s%s %s│%s", bold, padRight(h, widths[i]), reset, dim, reset)
	}
	fmt.Println()
	printBorder("├", "┼", "┤", widths)

	for _, k := range keys {
		privCell := green + center("✓", widths[2]) + reset
		if !k.HasPrivate {
			privCell = red + center("✗", widths[2]) + reset
		} else if k.PrivInsecure {
			privCell = yellow + center("!", widths[2]) + reset
		}

		agentCell := dim + center("-", widths[3]) + reset
		switch k.AgentStatus {
		case sshkeys.AgentLoaded:
			agentCell = green + center("✓", widths[3]) + reset
		case sshkeys.AgentNotLoaded:
			agentCell = dim + center("✗", widths[3]) + reset
		}

		commentCell := padRight(k.Comment, widths[5])
		if k.Comment == "" {
			commentCell = dim + padRight("(aucun)", widths[5]) + reset
		}

		fmt.Printf("%s│%s %s%s%s %s│%s %s%s%s %s│%s %s %s│%s %s %s│%s %s%s%s %s│%s %s %s│%s\n",
			dim, reset, bold+cyan, padRight(k.Name, widths[0]), reset,
			dim, reset, yellow, padRight(k.Type, widths[1]), reset,
			dim, reset, privCell,
			dim, reset, agentCell,
			dim, reset, dim, padRight(k.ModTime.Format("2006-01-02"), widths[4]), reset,
			dim, reset, commentCell,
			dim, reset,
		)
	}

	printBorder("╰", "┴", "╯", widths)
	fmt.Printf("%sAstuce : lance \"gossh\" pour l'interface interactive ou \"gossh view -n <nom>\"%s\n\n", dim, reset)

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
