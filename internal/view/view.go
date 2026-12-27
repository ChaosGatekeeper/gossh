package view

import (
	"fmt"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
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

	commentVal := k.Comment
	commentStyle := ""
	if commentVal == "" {
		commentVal = "(aucun)"
		commentStyle = dim
	}

	privVal := "✗ absente"
	privStyle := red
	if k.HasPrivate {
		if k.PrivInsecure {
			privVal = fmt.Sprintf("! présente (%04o - recommandé : 0600)", k.PrivPerm)
			privStyle = yellow
		} else {
			privVal = fmt.Sprintf("✓ présente (%04o)", k.PrivPerm)
			privStyle = green
		}
	}

	passVal := "-"
	passStyle := dim
	if k.HasPrivate {
		switch k.Passphrase {
		case sshkeys.PassphraseProtected:
			passVal = "✓ protégée"
			passStyle = green
		case sshkeys.PassphraseNone:
			passVal = "! aucune passphrase"
			passStyle = yellow
		default:
			passVal = "inconnue"
		}
	}

	agentVal := "indisponible"
	agentStyle := dim
	switch k.AgentStatus {
	case sshkeys.AgentLoaded:
		agentVal = "✓ chargée"
		agentStyle = green
	case sshkeys.AgentNotLoaded:
		agentVal = "✗ non chargée"
		agentStyle = dim
	}

	typeVal := k.Type
	if k.KeyBits > 0 {
		typeVal = fmt.Sprintf("%s (%d bits)", k.Type, k.KeyBits)
	}

	rows := []detailRow{
		{label: "Type", value: typeVal, style: yellow},
		{label: "Commentaire", value: commentVal, style: commentStyle},
		{label: "Empreinte", value: k.Fingerprint, style: cyan},
		{label: "Permissions", value: fmt.Sprintf("%04o", k.PubPerm), style: dim},
		{label: "Modifiée le", value: k.ModTime.Format("2006-01-02 15:04:05"), style: dim},
		{label: "Clé privée", value: privVal, style: privStyle},
		{label: "Passphrase", value: passVal, style: passStyle},
		{label: "Agent SSH", value: agentVal, style: agentStyle},
	}

	labelWidth := 0
	valueWidth := 0
	for _, r := range rows {
		if w := utf8.RuneCountInString(r.label); w > labelWidth {
			labelWidth = w
		}
		if w := utf8.RuneCountInString(r.value); w > valueWidth {
			valueWidth = w
		}
	}

	fmt.Printf("\n%sClé SSH%s %s%s%s %s(%s)%s\n", bold, reset, bold+cyan, k.Name, reset, dim, k.PubPath, reset)

	printTableBorder("╭", "┬", "╮", []int{labelWidth, valueWidth})
	for _, r := range rows {
		val := padRight(r.value, valueWidth)
		if r.style != "" {
			val = r.style + val + reset
		}
		fmt.Printf("%s│%s %s%s%s %s│%s %s %s│%s\n",
			dim, reset, bold, padRight(r.label, labelWidth), reset,
			dim, reset, val,
			dim, reset,
		)
	}
	printTableBorder("╰", "┴", "╯", []int{labelWidth, valueWidth})

	printConfigUsages(k.ConfigUsages, k.ConfigExists, sshDir)

	sepWidth := labelWidth + valueWidth + 7
	fmt.Printf("\n%sClé publique%s\n", bold, reset)
	fmt.Printf("%s%s%s\n", dim, strings.Repeat("─", sepWidth), reset)
	fmt.Printf("%s\n\n", k.RawPub)

	return nil
}

func printConfigUsages(usages []sshconfig.HostUsage, configExists bool, sshDir string) {
	if !configExists {
		fmt.Printf("\n%sUtilisée dans ~/.ssh/config%s %s(fichier absent)%s\n", bold, reset, dim, reset)
		return
	}

	if len(usages) == 0 {
		fmt.Printf("\n%sUtilisée dans ~/.ssh/config%s %s(aucun hôte configuré avec cette clé)%s\n", bold, reset, dim, reset)
		return
	}

	label := "hôtes"
	if len(usages) == 1 {
		label = "hôte"
	}
	fmt.Printf("\n%sUtilisée dans ~/.ssh/config%s %s(%d %s)%s\n", bold, reset, dim, len(usages), label, reset)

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
		user := u.User
		if user == "" {
			user = "-"
		}
		hostName := u.HostName
		if hostName == "" {
			hostName = "-"
		}
		port := u.Port
		if port == "" {
			port = "22"
		}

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

	printTableBorder("╭", "┬", "╮", widths)
	fmt.Printf("%s│%s", dim, reset)
	for i, h := range headers {
		fmt.Printf(" %s%s%s %s│%s", bold, padRight(h, widths[i]), reset, dim, reset)
	}
	fmt.Println()
	printTableBorder("├", "┼", "┤", widths)

	for _, row := range formatted {
		fmt.Printf("%s│%s", dim, reset)
		for i, v := range row {
			cell := padRight(v, widths[i])
			switch i {
			case 0:
				cell = bold + cyan + cell + reset
			case 1:
				if v == "-" {
					cell = dim + cell + reset
				}
			case 2:
				if v == "-" {
					cell = dim + cell + reset
				} else {
					cell = yellow + cell + reset
				}
			case 3, 4:
				cell = dim + cell + reset
			}
			fmt.Printf(" %s %s│%s", cell, dim, reset)
		}
		fmt.Println()
	}
	printTableBorder("╰", "┴", "╯", widths)
}

func printTableBorder(left, mid, right string, widths []int) {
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
