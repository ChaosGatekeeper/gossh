package tui

import (
	"fmt"
	"gossh/internal/sshkeys"
	"os/exec"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type connectStep int

const (
	connectPickHost connectStep = iota
	connectDirectInput
)

type connectModal struct {
	key         sshkeys.KeyInfo
	hosts       []sshkeys.ConnectTarget
	step        connectStep
	cursor      int
	focusPort   bool
	targetInput textinput.Model
	portInput   textinput.Model
	errMsg      string
}

type connectLaunch struct {
	label string
	cmd   *exec.Cmd
}

func newConnectModal(k sshkeys.KeyInfo) connectModal {
	hosts := k.ConcreteHosts()

	targetIn := textinput.New()
	targetIn.Placeholder = "ex: ubuntu@192.168.1.10"
	targetIn.CharLimit = 128
	targetIn.Width = 42
	targetIn.Prompt = "› "

	portIn := textinput.New()
	portIn.Placeholder = "22"
	portIn.CharLimit = 5
	portIn.Width = 10
	portIn.Prompt = "› "

	step := connectPickHost
	if len(hosts) == 0 {
		step = connectDirectInput
		targetIn.Focus()
	}

	return connectModal{
		key:         k,
		hosts:       hosts,
		step:        step,
		cursor:      0,
		targetInput: targetIn,
		portInput:   portIn,
	}
}

func (c *connectModal) focusCurrent() tea.Cmd {
	c.targetInput.Blur()
	c.portInput.Blur()
	if c.step != connectDirectInput {
		return nil
	}
	if c.focusPort {
		return c.portInput.Focus()
	}
	return c.targetInput.Focus()
}

func (c *connectModal) totalPickItems() int {
	n := len(c.hosts)
	if c.key.HasPrivate {
		n++ // option "+ Autre serveur (ssh -i ...)"
	}
	return n
}

// update retourne (tea.Cmd, cancelled, *connectLaunch).
func (c *connectModal) update(msg tea.Msg) (tea.Cmd, bool, *connectLaunch) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			c.errMsg = ""
			if c.step == connectDirectInput && len(c.hosts) > 0 {
				c.step = connectPickHost
				c.focusPort = false
				return c.focusCurrent(), false, nil
			}
			return nil, true, nil
		}

		if c.step == connectPickHost {
			total := c.totalPickItems()
			switch keyMsg.String() {
			case "up", "k":
				if c.cursor > 0 {
					c.cursor--
				}
				return nil, false, nil
			case "down", "j":
				if c.cursor < total-1 {
					c.cursor++
				}
				return nil, false, nil
			case "enter":
				if c.cursor >= 0 && c.cursor < len(c.hosts) {
					h := c.hosts[c.cursor]
					return nil, false, &connectLaunch{
						label: h.Alias,
						cmd:   sshkeys.SSHConnectHostCmd(h.Alias),
					}
				}
				if c.key.HasPrivate {
					c.step = connectDirectInput
					c.focusPort = false
					c.errMsg = ""
					return c.focusCurrent(), false, nil
				}
				return nil, false, nil
			}
			return nil, false, nil
		}

		// Étape saisie directe (user@host + port)
		switch keyMsg.String() {
		case "tab", "shift+tab", "down", "up":
			c.focusPort = !c.focusPort
			return c.focusCurrent(), false, nil

		case "enter":
			c.errMsg = ""
			if !c.key.HasPrivate {
				c.errMsg = "clé privée absente : connexion directe impossible"
				return nil, false, nil
			}
			target := strings.TrimSpace(c.targetInput.Value())
			if target == "" {
				c.errMsg = "indique une cible (ex: user@serveur)"
				c.focusPort = false
				return c.focusCurrent(), false, nil
			}
			if strings.ContainsAny(target, " \t") {
				c.errMsg = "la cible ne doit pas contenir d'espaces"
				c.focusPort = false
				return c.focusCurrent(), false, nil
			}
			port := strings.TrimSpace(c.portInput.Value())
			if port != "" {
				p, err := strconv.Atoi(port)
				if err != nil || p < 1 || p > 65535 {
					c.errMsg = "port invalide (1-65535)"
					c.focusPort = true
					return c.focusCurrent(), false, nil
				}
			}
			label := target
			if port != "" && port != "22" {
				label += ":" + port
			}
			return nil, false, &connectLaunch{
				label: label,
				cmd:   sshkeys.SSHConnectDirectCmd(c.key.PrivPath, target, port),
			}
		}
	}

	if c.step == connectDirectInput {
		var cmd tea.Cmd
		if c.focusPort {
			c.portInput, cmd = c.portInput.Update(msg)
		} else {
			c.targetInput, cmd = c.targetInput.Update(msg)
		}
		return cmd, false, nil
	}

	return nil, false, nil
}

func (c *connectModal) view(maxWidth int) string {
	modalW := 64
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(44, maxWidth-6)
	}

	var b strings.Builder
	b.WriteString(appTitleStyle.Render(" Session SSH ") + "  " + hostNameStyle.Render(c.key.Name) + "\n\n")

	if c.step == connectPickHost {
		b.WriteString(lipgloss.NewStyle().Bold(true).Render("Choisis un hôte configuré dans ~/.ssh/config") + "\n\n")
		for i, h := range c.hosts {
			cursor := "  "
			nameStyle := normalItemStyle
			if i == c.cursor {
				cursor = "▸ "
				nameStyle = selectedItemStyle
			}
			target := formatTarget(h.User, h.HostName, h.Port)
			b.WriteString(nameStyle.Render(fmt.Sprintf("%s%s", cursor, h.Alias)) +
				mutedStyle.Render(" → ") + keyTypeBadgeStyle.Render(target) + "\n")
		}
		if c.key.HasPrivate {
			idx := len(c.hosts)
			cursor := "  "
			itemStyle := mutedStyle
			if c.cursor == idx {
				cursor = "▸ "
				itemStyle = selectedItemStyle
			}
			b.WriteString("\n" + itemStyle.Render(cursor+"+ Autre serveur (ssh -i "+c.key.Name+" ...)") + "\n")
		}

		// Aperçu commande
		b.WriteString("\n")
		if c.cursor < len(c.hosts) {
			b.WriteString(mutedStyle.Render("Commande : ") + fingerprintStyle.Render("ssh "+c.hosts[c.cursor].Alias) + "\n")
		} else {
			b.WriteString(mutedStyle.Render("Ouvrir la saisie manuelle user@host") + "\n")
		}

		b.WriteString("\n" + helpPair("↑/↓", "choisir") + "  " + helpPair("Entrée", "connecter") + "  " + helpPair("Esc", "annuler"))
	} else {
		if !c.key.HasPrivate {
			b.WriteString(dangerStyle.Render("✗ Clé privée absente") + "\n")
			b.WriteString(mutedStyle.Render("Aucun hôte ~/.ssh/config lié et pas de clé privée locale.") + "\n\n")
			b.WriteString(helpPair("Esc", "fermer"))
		} else {
			b.WriteString(lipgloss.NewStyle().Bold(true).Render("Connexion directe avec cette clé") + "\n\n")

			targetLabel := "Cible (user@host)"
			portLabel := "Port (optionnel)"
			if !c.focusPort {
				targetLabel = sectionTitleStyle.Render(targetLabel)
				portLabel = mutedStyle.Render(portLabel)
			} else {
				targetLabel = mutedStyle.Render(targetLabel)
				portLabel = sectionTitleStyle.Render(portLabel)
			}

			b.WriteString(targetLabel + "\n")
			b.WriteString(c.targetInput.View() + "\n\n")
			b.WriteString(portLabel + "\n")
			b.WriteString(c.portInput.View() + "\n\n")

			previewTarget := strings.TrimSpace(c.targetInput.Value())
			if previewTarget == "" {
				previewTarget = "<user@host>"
			}
			previewCmd := fmt.Sprintf("ssh -i ~/.ssh/%s -o IdentitiesOnly=yes", c.key.Name)
			if p := strings.TrimSpace(c.portInput.Value()); p != "" && p != "22" {
				previewCmd += " -p " + p
			}
			previewCmd += " " + previewTarget
			b.WriteString(mutedStyle.Render("Commande : ") + fingerprintStyle.Render(truncate(previewCmd, modalW-18)) + "\n")

			if c.errMsg != "" {
				b.WriteString("\n" + dangerStyle.Render("✗ "+c.errMsg) + "\n")
			}

			escDesc := "annuler"
			if len(c.hosts) > 0 {
				escDesc = "retour"
			}
			b.WriteString("\n" + helpPair("Tab", "champ suivant") + "  " + helpPair("Entrée", "connecter") + "  " + helpPair("Esc", escDesc))
		}
	}

	return modalStyle.Width(modalW).Render(b.String())
}
