package tui

import (
	"fmt"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type keyActionID int

const (
	actionNone keyActionID = iota
	actionSSH
	actionTunnel
	actionTest
	actionDeploy
	actionAddHost
	actionCopy
	actionRegenPub
	actionAgent
	actionChangePass
	actionFixPerms
	actionDelete
	// Actions spécifiques à la vue Hôtes
	actionHostSSH
	actionHostTunnel
	actionHostTest
	actionHostEdit
	actionHostPurgeKnown
	actionHostJumpKey
	actionHostAdd
	actionHostDelete
)

type paletteItem struct {
	id       keyActionID
	group    string
	shortcut string
	label    string
	hint     string
	danger   bool
	warn     bool
}

type actionPalette struct {
	title  string
	items  []paletteItem
	cursor int
}

func newKeyActionPalette(k sshkeys.KeyInfo) actionPalette {
	agentLabel := "Charger dans ssh-agent"
	if k.AgentStatus == sshkeys.AgentLoaded {
		agentLabel = "Décharger de ssh-agent"
	}

	sshHint := ""
	if hosts := k.ConcreteHosts(); len(hosts) == 1 {
		sshHint = hosts[0].Alias
	} else if len(hosts) > 1 {
		sshHint = fmt.Sprintf("%d hôtes", len(hosts))
	}

	hostHint := "0 hôte lié"
	if n := len(k.ConfigUsages); n == 1 {
		hostHint = "1 hôte lié"
	} else if n > 1 {
		hostHint = fmt.Sprintf("%d hôtes liés", n)
	}

	items := []paletteItem{
		{id: actionSSH, group: "CONNEXION & SERVEURS", shortcut: "s", label: "Ouvrir une session SSH", hint: sshHint},
		{id: actionTunnel, group: "CONNEXION & SERVEURS", shortcut: "f", label: "Ouvrir un tunnel SSH", hint: "port forwarding -L"},
		{id: actionTest, group: "CONNEXION & SERVEURS", shortcut: "t", label: "Tester la connexion SSH"},
		{id: actionDeploy, group: "CONNEXION & SERVEURS", shortcut: "u", label: "Déployer sur un serveur", hint: "ssh-copy-id"},
		{id: actionAddHost, group: "CONNEXION & SERVEURS", shortcut: "h", label: "Associer un hôte", hint: hostHint},
	}

	if !k.HasPub && k.HasPrivate {
		items = append(items, paletteItem{
			id: actionRegenPub, group: "CLÉ & SÉCURITÉ", shortcut: "g", label: "Régénérer le fichier .pub", hint: "ssh-keygen -y", warn: true,
		})
	} else {
		items = append(items, paletteItem{
			id: actionCopy, group: "CLÉ & SÉCURITÉ", shortcut: "c", label: "Copier la clé publique",
		})
	}

	items = append(items, paletteItem{
		id: actionAgent, group: "CLÉ & SÉCURITÉ", shortcut: "a", label: agentLabel,
	})

	if k.HasPrivate {
		passHint := "protégée"
		passWarn := false
		if k.Passphrase == sshkeys.PassphraseNone {
			passHint = "aucune !"
			passWarn = true
		}
		items = append(items, paletteItem{
			id: actionChangePass, group: "CLÉ & SÉCURITÉ", shortcut: "m", label: "Changer la passphrase", hint: passHint, warn: passWarn,
		})
	}

	if k.NeedsPermFix() {
		items = append(items, paletteItem{
			id: actionFixPerms, group: "CLÉ & SÉCURITÉ", shortcut: "p", label: "Corriger les permissions", hint: "0600 / 0644", warn: true,
		})
	}

	items = append(items, paletteItem{
		id: actionDelete, group: "ZONE DANGER", shortcut: "d", label: "Supprimer cette clé", danger: true,
	})

	return actionPalette{
		title:  k.Name,
		items:  items,
		cursor: 0,
	}
}

func newHostActionPalette(h sshconfig.HostEntry) actionPalette {
	var items []paletteItem

	if !h.IsWildcard {
		items = append(items,
			paletteItem{id: actionHostSSH, group: "CONNEXION", shortcut: "s", label: "Ouvrir une session SSH", hint: "ssh " + h.FirstAlias()},
			paletteItem{id: actionHostTunnel, group: "CONNEXION", shortcut: "f", label: "Ouvrir un tunnel SSH", hint: "port forwarding -L"},
			paletteItem{id: actionHostTest, group: "CONNEXION", shortcut: "t", label: "Tester la connexion SSH"},
		)
	}

	if h.InMainConfig && !h.IsWildcard {
		items = append(items, paletteItem{
			id: actionHostEdit, group: "CONFIGURATION", shortcut: "e", label: "Éditer cet hôte", hint: "~/.ssh/config",
		})
	}
	if h.PrimaryKeyName != "" {
		items = append(items, paletteItem{
			id: actionHostJumpKey, group: "CONFIGURATION", shortcut: "g", label: "Voir la clé associée", hint: h.PrimaryKeyName,
		})
	}
	if !h.IsWildcard {
		items = append(items, paletteItem{
			id: actionHostPurgeKnown, group: "CONFIGURATION", shortcut: "x", label: "Purger de known_hosts", hint: "ssh-keygen -R",
		})
	}
	items = append(items, paletteItem{
		id: actionHostAdd, group: "CONFIGURATION", shortcut: "n", label: "Ajouter un nouvel hôte", hint: "~/.ssh/config",
	})

	if h.InMainConfig {
		items = append(items, paletteItem{
			id: actionHostDelete, group: "ZONE DANGER", shortcut: "d", label: "Supprimer cet hôte", hint: "~/.ssh/config", danger: true,
		})
	}

	return actionPalette{
		title:  h.Host,
		items:  items,
		cursor: 0,
	}
}

// update retourne (cancelled, chosenAction).
func (p *actionPalette) update(msg tea.Msg) (bool, keyActionID) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return false, actionNone
	}
	if len(p.items) == 0 {
		return true, actionNone
	}

	switch keyMsg.String() {
	case "esc", "q":
		return true, actionNone
	case "up", "k":
		if p.cursor > 0 {
			p.cursor--
		} else {
			p.cursor = len(p.items) - 1
		}
		return false, actionNone
	case "down", "j":
		if p.cursor < len(p.items)-1 {
			p.cursor++
		} else {
			p.cursor = 0
		}
		return false, actionNone
	case "enter":
		if p.cursor >= 0 && p.cursor < len(p.items) {
			return false, p.items[p.cursor].id
		}
		return true, actionNone
	default:
		for _, item := range p.items {
			if keyMsg.String() == item.shortcut {
				return false, item.id
			}
		}
	}
	return false, actionNone
}

func (p *actionPalette) view(maxWidth int) string {
	modalW := 66
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(46, maxWidth-6)
	}
	innerW := modalW - 8

	groupTitleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(colorMuted)

	var b strings.Builder
	b.WriteString(appTitleStyle.Render(" ACTIONS ") + "  " + hostNameStyle.Render(p.title) + "\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("─", innerW)) + "\n")

	lastGroup := ""
	for i, item := range p.items {
		if item.group != lastGroup {
			b.WriteString("\n")
			if item.danger {
				b.WriteString(dangerStyle.Render("  "+item.group) + "\n")
			} else {
				b.WriteString(groupTitleStyle.Render("  "+item.group) + "\n")
			}
			lastGroup = item.group
		}

		selected := i == p.cursor

		prefix := "   "
		if selected {
			prefix = " ▸ "
		}

		rightTag := "[" + item.shortcut + "] "
		leftText := item.label
		hintText := ""
		if item.hint != "" {
			hintText = "  ·  " + item.hint
		}

		usedW := utf8.RuneCountInString(prefix) +
			utf8.RuneCountInString(leftText) +
			utf8.RuneCountInString(hintText) +
			utf8.RuneCountInString(rightTag)
		gap := max(2, innerW-usedW)

		if selected {
			row := prefix + leftText + hintText + strings.Repeat(" ", gap) + rightTag
			if item.danger {
				b.WriteString(dangerButtonStyle.Padding(0, 0).Render(row) + "\n")
			} else {
				b.WriteString(selectedItemStyle.Render(row) + "\n")
			}
		} else {
			labelRendered := normalItemStyle.Render(prefix + leftText)
			if item.danger {
				labelRendered = dangerStyle.Render(prefix + leftText)
			} else if item.warn {
				labelRendered = warningStyle.Render(prefix + leftText)
			}
			hintRendered := ""
			if hintText != "" {
				if item.warn {
					hintRendered = warningStyle.Render(hintText)
				} else {
					hintRendered = mutedStyle.Render(hintText)
				}
			}
			b.WriteString(labelRendered + hintRendered + strings.Repeat(" ", gap) + shortcutBadgeStyle.Render(rightTag) + "\n")
		}
	}

	b.WriteString("\n" + mutedStyle.Render(strings.Repeat("─", innerW)) + "\n")
	b.WriteString(" " + helpPair("↑/↓", "choisir") + "   " + helpPair("Entrée", "exécuter") + "   " + helpPair("Esc", "fermer"))

	return modalStyle.Padding(1, 3).Width(modalW).Render(b.String())
}

func renderHelpModal(maxWidth int) string {
	modalW := 66
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(46, maxWidth-6)
	}
	innerW := modalW - 8

	row := func(k, desc string) string {
		keyCol := shortcutBadgeStyle.Width(16).Render(k)
		return "  " + keyCol + normalItemStyle.Render(desc) + "\n"
	}

	var b strings.Builder
	b.WriteString(renderBrand() + "  " + mutedStyle.Render("Raccourcis clavier") + "\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("─", innerW)) + "\n\n")

	b.WriteString(sectionTitleStyle.Render("NAVIGATION") + "\n")
	b.WriteString(row("Tab", "Basculer entre Clés, Hôtes et Serveurs"))
	b.WriteString(row("↑ / ↓ · j / k", "Naviguer (ou clic / molette souris)"))
	b.WriteString(row("PgUp / PgDn", "Scroller le panneau de détails (ou molette)"))
	b.WriteString(row("/", "Filtrer en direct"))
	b.WriteString(row("r", "Rafraîchir clés, hôtes et agent SSH"))

	b.WriteString("\n" + sectionTitleStyle.Render("ACTIONS RAPIDES") + "\n")
	b.WriteString(row("Entrée", "Ouvrir la palette d'actions contextuelle"))
	b.WriteString(row("s / f / t", "Session SSH / Tunnel (-L) / Tester la connexion"))
	b.WriteString(row("u / h", "Déployer (ssh-copy-id) / Associer un hôte"))
	b.WriteString(row("c / a / m / p", "Copier / Agent / Passphrase / Fix permissions"))
	b.WriteString(row("g", "Régénérer .pub (clé orpheline) ou aller vers la clé"))
	b.WriteString(row("e / x", "Éditer un hôte / Purger de known_hosts (Vue Hôtes)"))
	b.WriteString(row("n / d", "Créer (clé ou hôte) / Supprimer"))

	b.WriteString("\n" + mutedStyle.Render(strings.Repeat("─", innerW)) + "\n")
	b.WriteString(" " + helpPair("Esc / ?", "fermer"))

	return modalStyle.Padding(1, 3).Width(modalW).Render(b.String())
}
