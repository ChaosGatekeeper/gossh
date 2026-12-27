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

type deployStep int

const (
	deployPickHost deployStep = iota
	deployDirectInput
)

type deployModal struct {
	key         sshkeys.KeyInfo
	hosts       []sshkeys.ConnectTarget
	step        deployStep
	cursor      int
	focusPort   bool
	targetInput textinput.Model
	portInput   textinput.Model
	errMsg      string
}

type deployLaunch struct {
	label string
	cmd   *exec.Cmd
}

func newDeployModal(k sshkeys.KeyInfo) deployModal {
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

	step := deployPickHost
	if len(hosts) == 0 {
		step = deployDirectInput
		targetIn.Focus()
	}

	return deployModal{
		key:         k,
		hosts:       hosts,
		step:        step,
		cursor:      0,
		targetInput: targetIn,
		portInput:   portIn,
	}
}

func (d *deployModal) focusCurrent() tea.Cmd {
	d.targetInput.Blur()
	d.portInput.Blur()
	if d.step != deployDirectInput {
		return nil
	}
	if d.focusPort {
		return d.portInput.Focus()
	}
	return d.targetInput.Focus()
}

func (d *deployModal) update(msg tea.Msg) (tea.Cmd, bool, *deployLaunch) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			d.errMsg = ""
			if d.step == deployDirectInput && len(d.hosts) > 0 {
				d.step = deployPickHost
				d.focusPort = false
				return d.focusCurrent(), false, nil
			}
			return nil, true, nil
		}

		if d.step == deployPickHost {
			total := len(d.hosts) + 1 // + "Autre serveur"
			switch keyMsg.String() {
			case "up", "k":
				if d.cursor > 0 {
					d.cursor--
				}
				return nil, false, nil
			case "down", "j":
				if d.cursor < total-1 {
					d.cursor++
				}
				return nil, false, nil
			case "enter":
				d.errMsg = ""
				if d.cursor < len(d.hosts) {
					h := d.hosts[d.cursor]
					cmd, err := sshkeys.SSHCopyIDCmd(d.key.PubPath, h.Alias, "")
					if err != nil {
						d.errMsg = err.Error()
						return nil, false, nil
					}
					return nil, false, &deployLaunch{
						label: h.Alias,
						cmd:   cmd,
					}
				}
				d.step = deployDirectInput
				d.focusPort = false
				return d.focusCurrent(), false, nil
			}
			return nil, false, nil
		}

		switch keyMsg.String() {
		case "tab", "shift+tab", "up", "down":
			d.focusPort = !d.focusPort
			return d.focusCurrent(), false, nil

		case "enter":
			d.errMsg = ""
			target := strings.TrimSpace(d.targetInput.Value())
			if target == "" {
				d.errMsg = "indique une cible (ex: user@serveur)"
				d.focusPort = false
				return d.focusCurrent(), false, nil
			}
			if strings.ContainsAny(target, " \t") {
				d.errMsg = "la cible ne doit pas contenir d'espaces"
				d.focusPort = false
				return d.focusCurrent(), false, nil
			}
			port := strings.TrimSpace(d.portInput.Value())
			if port != "" {
				p, err := strconv.Atoi(port)
				if err != nil || p < 1 || p > 65535 {
					d.errMsg = "port invalide (1-65535)"
					d.focusPort = true
					return d.focusCurrent(), false, nil
				}
			}
			cmd, err := sshkeys.SSHCopyIDCmd(d.key.PubPath, target, port)
			if err != nil {
				d.errMsg = err.Error()
				return nil, false, nil
			}
			label := target
			if port != "" && port != "22" {
				label += ":" + port
			}
			return nil, false, &deployLaunch{
				label: label,
				cmd:   cmd,
			}
		}
	}

	if d.step == deployDirectInput {
		var cmd tea.Cmd
		if d.focusPort {
			d.portInput, cmd = d.portInput.Update(msg)
		} else {
			d.targetInput, cmd = d.targetInput.Update(msg)
		}
		return cmd, false, nil
	}

	return nil, false, nil
}

func (d *deployModal) view(maxWidth int) string {
	modalW := 64
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(44, maxWidth-6)
	}

	var b strings.Builder
	b.WriteString(appTitleStyle.Render(" Déployer la clé (ssh-copy-id) ") + "  " + hostNameStyle.Render(d.key.Name) + "\n\n")

	if d.step == deployPickHost {
		b.WriteString(lipgloss.NewStyle().Bold(true).Render("Choisis le serveur distant") + "\n")
		b.WriteString(mutedStyle.Render("Copie la clé publique dans ~/.ssh/authorized_keys du serveur.") + "\n\n")

		for i, h := range d.hosts {
			cursor := "  "
			nameStyle := normalItemStyle
			if i == d.cursor {
				cursor = "▸ "
				nameStyle = selectedItemStyle
			}
			target := formatTarget(h.User, h.HostName, h.Port)
			b.WriteString(nameStyle.Render(fmt.Sprintf("%s%s", cursor, h.Alias)) +
				mutedStyle.Render(" → ") + keyTypeBadgeStyle.Render(target) + "\n")
		}

		idx := len(d.hosts)
		cursor := "  "
		itemStyle := mutedStyle
		if d.cursor == idx {
			cursor = "▸ "
			itemStyle = selectedItemStyle
		}
		b.WriteString("\n" + itemStyle.Render(cursor+"+ Autre serveur (user@host)") + "\n\n")

		if d.cursor < len(d.hosts) {
			cmdPreview := fmt.Sprintf("ssh-copy-id -i ~/.ssh/%s.pub %s", d.key.Name, d.hosts[d.cursor].Alias)
			b.WriteString(mutedStyle.Render("Commande : ") + fingerprintStyle.Render(truncate(cmdPreview, modalW-18)) + "\n")
		} else {
			b.WriteString(mutedStyle.Render("Ouvrir la saisie manuelle user@host") + "\n")
		}

		if d.errMsg != "" {
			b.WriteString("\n" + dangerStyle.Render("✗ "+d.errMsg) + "\n")
		}
		b.WriteString("\n" + helpPair("↑/↓", "choisir") + "  " + helpPair("Entrée", "déployer") + "  " + helpPair("Esc", "annuler"))
	} else {
		b.WriteString(lipgloss.NewStyle().Bold(true).Render("Serveur cible") + "\n")
		b.WriteString(mutedStyle.Render("Copie "+d.key.Name+".pub vers ~/.ssh/authorized_keys du serveur.") + "\n\n")

		targetLabel := "Cible (user@host)"
		portLabel := "Port (optionnel)"
		if !d.focusPort {
			targetLabel = sectionTitleStyle.Render(targetLabel)
			portLabel = mutedStyle.Render(portLabel)
		} else {
			targetLabel = mutedStyle.Render(targetLabel)
			portLabel = sectionTitleStyle.Render(portLabel)
		}

		b.WriteString(targetLabel + "\n")
		b.WriteString(d.targetInput.View() + "\n\n")
		b.WriteString(portLabel + "\n")
		b.WriteString(d.portInput.View() + "\n\n")

		previewTarget := strings.TrimSpace(d.targetInput.Value())
		if previewTarget == "" {
			previewTarget = "<user@host>"
		}
		previewCmd := fmt.Sprintf("ssh-copy-id -i ~/.ssh/%s.pub", d.key.Name)
		if p := strings.TrimSpace(d.portInput.Value()); p != "" && p != "22" {
			previewCmd += " -p " + p
		}
		previewCmd += " " + previewTarget
		b.WriteString(mutedStyle.Render("Commande : ") + fingerprintStyle.Render(truncate(previewCmd, modalW-18)) + "\n")

		if d.errMsg != "" {
			b.WriteString("\n" + dangerStyle.Render("✗ "+d.errMsg) + "\n")
		}

		escDesc := "annuler"
		if len(d.hosts) > 0 {
			escDesc = "retour"
		}
		b.WriteString("\n" + helpPair("Tab", "champ") + "  " + helpPair("Entrée", "déployer") + "  " + helpPair("Esc", escDesc))
	}

	return modalStyle.Width(modalW).Render(b.String())
}
