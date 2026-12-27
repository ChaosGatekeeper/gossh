package view

import (
	"fmt"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
	"gossh/internal/termfmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type detailRow struct {
	label string
	value string
	style string
}

func ViewKey(name string) error {
	k, err := sshkeys.Get(name)
	if err != nil {
		return err
	}
	sshDir := filepath.Dir(k.PubPath)
	rows := buildDetailRows(k)

	labelWidth, valueWidth := 0, 0
	for _, r := range rows {
		if w := utf8.RuneCountInString(r.label); w > labelWidth {
			labelWidth = w
		}
		if w := utf8.RuneCountInString(r.value); w > valueWidth {
			valueWidth = w
		}
	}

	fmt.Printf("\n%sClé SSH%s %s%s%s %s(%s)%s\n",
		termfmt.Bold, termfmt.Reset, termfmt.Bold+termfmt.Cyan, k.Name, termfmt.Reset, termfmt.Dim, k.PubPath, termfmt.Reset)

	termfmt.PrintBorder("╭", "┬", "╮", []int{labelWidth, valueWidth})
	for _, r := range rows {
		val := termfmt.PadRight(r.value, valueWidth)
		if r.style != "" {
			val = r.style + val + termfmt.Reset
		}
		fmt.Printf("%s│%s %s%s%s %s│%s %s %s│%s\n",
			termfmt.Dim, termfmt.Reset, termfmt.Bold, termfmt.PadRight(r.label, labelWidth), termfmt.Reset,
			termfmt.Dim, termfmt.Reset, val,
			termfmt.Dim, termfmt.Reset,
		)
	}
	termfmt.PrintBorder("╰", "┴", "╯", []int{labelWidth, valueWidth})

	printConfigUsages(k.ConfigUsages, k.ConfigExists, sshDir)

	sepWidth := labelWidth + valueWidth + 7
	fmt.Printf("\n%sClé publique%s\n", termfmt.Bold, termfmt.Reset)
	fmt.Printf("%s%s%s\n", termfmt.Dim, strings.Repeat("─", sepWidth), termfmt.Reset)
	fmt.Printf("%s\n\n", k.RawPub)

	return nil
}

func buildDetailRows(k *sshkeys.KeyInfo) []detailRow {
	commentVal, commentStyle := k.Comment, ""
	if commentVal == "" {
		commentVal, commentStyle = "(aucun)", termfmt.Dim
	}

	privVal, privStyle := "✗ absente", termfmt.Red
	if k.HasPrivate {
		if k.PrivInsecure {
			privVal = fmt.Sprintf("! présente (%04o - recommandé : 0600)", k.PrivPerm)
			privStyle = termfmt.Yellow
		} else {
			privVal = fmt.Sprintf("✓ présente (%04o)", k.PrivPerm)
			privStyle = termfmt.Green
		}
	}

	passVal, passStyle := "-", termfmt.Dim
	if k.HasPrivate {
		switch k.Passphrase {
		case sshkeys.PassphraseProtected:
			passVal, passStyle = "✓ protégée", termfmt.Green
		case sshkeys.PassphraseNone:
			passVal, passStyle = "! aucune passphrase", termfmt.Yellow
		default:
			passVal = "inconnue"
		}
	}

	agentVal, agentStyle := "indisponible", termfmt.Dim
	switch k.AgentStatus {
	case sshkeys.AgentLoaded:
		agentVal, agentStyle = "✓ chargée", termfmt.Green
	case sshkeys.AgentNotLoaded:
		agentVal = "✗ non chargée"
	}

	typeVal := k.Type
	if k.KeyBits > 0 {
		typeVal = fmt.Sprintf("%s (%d bits)", k.Type, k.KeyBits)
	}

	return []detailRow{
		{label: "Type", value: typeVal, style: termfmt.Yellow},
		{label: "Commentaire", value: commentVal, style: commentStyle},
		{label: "Empreinte", value: k.Fingerprint, style: termfmt.Cyan},
		{label: "Permissions", value: fmt.Sprintf("%04o", k.PubPerm), style: termfmt.Dim},
		{label: "Modifiée le", value: k.ModTime.Format("2006-01-02 15:04:05"), style: termfmt.Dim},
		{label: "Clé privée", value: privVal, style: privStyle},
		{label: "Passphrase", value: passVal, style: passStyle},
		{label: "Agent SSH", value: agentVal, style: agentStyle},
	}
}

func printConfigUsages(usages []sshconfig.HostUsage, configExists bool, sshDir string) {
	if !configExists {
		fmt.Printf("\n%sUtilisée dans ~/.ssh/config%s %s(fichier absent)%s\n",
			termfmt.Bold, termfmt.Reset, termfmt.Dim, termfmt.Reset)
		return
	}
	if len(usages) == 0 {
		fmt.Printf("\n%sUtilisée dans ~/.ssh/config%s %s(aucun hôte configuré avec cette clé)%s\n",
			termfmt.Bold, termfmt.Reset, termfmt.Dim, termfmt.Reset)
		return
	}

	label := "hôtes"
	if len(usages) == 1 {
		label = "hôte"
	}
	fmt.Printf("\n%sUtilisée dans ~/.ssh/config%s %s(%d %s)%s\n",
		termfmt.Bold, termfmt.Reset, termfmt.Dim, len(usages), label, termfmt.Reset)

	mainConfig := filepath.Join(sshDir, "config")
	showSource := false
	for _, u := range usages {
		if u.Source != mainConfig {
			showSource = true
			break
		}
	}

	headers := []string{"HOST", "USER", "HOSTNAME", "PORT"}
	if showSource {
		headers = append(headers, "SOURCE")
	}

	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}

	formatted := make([][]string, 0, len(usages))
	for _, u := range usages {
		user := valueOrDefault(u.User, "-")
		hostName := valueOrDefault(u.HostName, "-")
		port := valueOrDefault(u.Port, "22")

		row := []string{u.Host, user, hostName, port}
		if showSource {
			rel, err := filepath.Rel(sshDir, u.Source)
			if err != nil || strings.HasPrefix(rel, "..") {
				rel = u.Source
			}
			row = append(row, rel)
		}
		for i, v := range row {
			if w := utf8.RuneCountInString(v); w > widths[i] {
				widths[i] = w
			}
		}
		formatted = append(formatted, row)
	}

	termfmt.PrintBorder("╭", "┬", "╮", widths)
	fmt.Printf("%s│%s", termfmt.Dim, termfmt.Reset)
	for i, h := range headers {
		fmt.Printf(" %s%s%s %s│%s", termfmt.Bold, termfmt.PadRight(h, widths[i]), termfmt.Reset, termfmt.Dim, termfmt.Reset)
	}
	fmt.Println()
	termfmt.PrintBorder("├", "┼", "┤", widths)

	for _, row := range formatted {
		fmt.Printf("%s│%s", termfmt.Dim, termfmt.Reset)
		for i, v := range row {
			cell := formatUsageCell(i, v, widths[i])
			fmt.Printf(" %s %s│%s", cell, termfmt.Dim, termfmt.Reset)
		}
		fmt.Println()
	}
	termfmt.PrintBorder("╰", "┴", "╯", widths)
}

func formatUsageCell(col int, v string, width int) string {
	cell := termfmt.PadRight(v, width)
	switch col {
	case 0:
		return termfmt.Bold + termfmt.Cyan + cell + termfmt.Reset
	case 1:
		if v == "-" {
			return termfmt.Dim + cell + termfmt.Reset
		}
		return cell
	case 2:
		if v == "-" {
			return termfmt.Dim + cell + termfmt.Reset
		}
		return termfmt.Yellow + cell + termfmt.Reset
	default:
		return termfmt.Dim + cell + termfmt.Reset
	}
}

func valueOrDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
