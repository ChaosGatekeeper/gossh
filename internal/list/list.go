package list

import (
	"fmt"
	"gossh/internal/sshkeys"
	"gossh/internal/termfmt"
	"unicode/utf8"
)

func ListKey() error {
	keys, sshDir, err := sshkeys.ListAll()
	if err != nil {
		return err
	}

	if len(keys) == 0 {
		fmt.Printf("%sAucune clé SSH trouvée dans %s%s\n", termfmt.Yellow, sshDir, termfmt.Reset)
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
		vals := []string{k.Name, k.Type, "✓", "✓", k.ModTime.Format("2006-01-02"), commentText}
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
	fmt.Printf("\n%sClés SSH%s %s(%d %s dans %s)%s\n",
		termfmt.Bold, termfmt.Reset, termfmt.Dim, len(keys), label, sshDir, termfmt.Reset)

	termfmt.PrintBorder("╭", "┬", "╮", widths)
	fmt.Printf("%s│%s", termfmt.Dim, termfmt.Reset)
	for i, h := range headers {
		fmt.Printf(" %s%s%s %s│%s", termfmt.Bold, termfmt.PadRight(h, widths[i]), termfmt.Reset, termfmt.Dim, termfmt.Reset)
	}
	fmt.Println()
	termfmt.PrintBorder("├", "┼", "┤", widths)

	for _, k := range keys {
		privCell := formatPrivateCell(k, widths[2])
		agentCell := formatAgentCell(k.AgentStatus, widths[3])

		commentCell := termfmt.PadRight(k.Comment, widths[5])
		if k.Comment == "" {
			commentCell = termfmt.Dim + termfmt.PadRight("(aucun)", widths[5]) + termfmt.Reset
		}

		fmt.Printf("%s│%s %s%s%s %s│%s %s%s%s %s│%s %s %s│%s %s %s│%s %s%s%s %s│%s %s %s│%s\n",
			termfmt.Dim, termfmt.Reset, termfmt.Bold+termfmt.Cyan, termfmt.PadRight(k.Name, widths[0]), termfmt.Reset,
			termfmt.Dim, termfmt.Reset, termfmt.Yellow, termfmt.PadRight(k.Type, widths[1]), termfmt.Reset,
			termfmt.Dim, termfmt.Reset, privCell,
			termfmt.Dim, termfmt.Reset, agentCell,
			termfmt.Dim, termfmt.Reset, termfmt.Dim, termfmt.PadRight(k.ModTime.Format("2006-01-02"), widths[4]), termfmt.Reset,
			termfmt.Dim, termfmt.Reset, commentCell,
			termfmt.Dim, termfmt.Reset,
		)
	}

	termfmt.PrintBorder("╰", "┴", "╯", widths)
	fmt.Printf("%sAstuce : lance \"gossh\" pour l'interface interactive ou \"gossh view -n <nom>\"%s\n\n",
		termfmt.Dim, termfmt.Reset)

	return nil
}

func formatPrivateCell(k sshkeys.KeyInfo, width int) string {
	if !k.HasPrivate {
		return termfmt.Red + termfmt.Center("✗", width) + termfmt.Reset
	}
	if k.PrivInsecure {
		return termfmt.Yellow + termfmt.Center("!", width) + termfmt.Reset
	}
	return termfmt.Green + termfmt.Center("✓", width) + termfmt.Reset
}

func formatAgentCell(status sshkeys.AgentStatus, width int) string {
	switch status {
	case sshkeys.AgentLoaded:
		return termfmt.Green + termfmt.Center("✓", width) + termfmt.Reset
	case sshkeys.AgentNotLoaded:
		return termfmt.Dim + termfmt.Center("✗", width) + termfmt.Reset
	default:
		return termfmt.Dim + termfmt.Center("-", width) + termfmt.Reset
	}
}
