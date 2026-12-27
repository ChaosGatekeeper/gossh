package tui

import (
	"fmt"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type hostModal struct {
	keyName       string
	existingHosts []string
	sshDir        string
	inputs        []textinput.Model // 0: Host, 1: HostName, 2: User, 3: Port, 4: IdentityFile
	customID      bool
	focus         int
	errMsg        string
}

func newHostModal(k sshkeys.KeyInfo, sshDir string) hostModal {
	idFile := "~/.ssh/" + k.Name
	if !k.HasPrivate && k.HasPub {
		idFile = "~/.ssh/" + k.Name + ".pub"
	}
	existing := make([]string, 0, len(k.ConfigUsages))
	for _, u := range k.ConfigUsages {
		existing = append(existing, u.Host)
	}
	m := buildHostModal(k.Name, idFile, sshDir, false)
	m.existingHosts = existing
	return m
}

func newHostModalGeneric(defaultKeyName, sshDir string) hostModal {
	idFile := "~/.ssh/id_ed25519"
	if defaultKeyName != "" {
		idFile = "~/.ssh/" + defaultKeyName
	}
	return buildHostModal("Nouvel hôte", idFile, sshDir, true)
}

func buildHostModal(title, idFile, sshDir string, customID bool) hostModal {
	hostIn := textinput.New()
	hostIn.Placeholder = "ex: prod-api ou github-work"
	hostIn.CharLimit = 64
	hostIn.Width = 42
	hostIn.Prompt = "› "
	hostIn.Focus()

	hostNameIn := textinput.New()
	hostNameIn.Placeholder = "ex: github.com ou 10.0.0.42"
	hostNameIn.CharLimit = 128
	hostNameIn.Width = 42
	hostNameIn.Prompt = "› "

	userIn := textinput.New()
	userIn.Placeholder = "ex: git, ubuntu (optionnel)"
	userIn.CharLimit = 64
	userIn.Width = 42
	userIn.Prompt = "› "

	portIn := textinput.New()
	portIn.Placeholder = "22 (optionnel)"
	portIn.CharLimit = 5
	portIn.Width = 14
	portIn.Prompt = "› "

	idIn := textinput.New()
	idIn.Placeholder = "~/.ssh/id_ed25519"
	idIn.SetValue(idFile)
	idIn.CharLimit = 128
	idIn.Width = 42
	idIn.Prompt = "› "

	return hostModal{
		keyName:  title,
		sshDir:   sshDir,
		inputs:   []textinput.Model{hostIn, hostNameIn, userIn, portIn, idIn},
		customID: customID,
		focus:    0,
	}
}

func (h *hostModal) editableCount() int {
	if h.customID {
		return len(h.inputs)
	}
	return 4
}

func (h *hostModal) focusCurrent() tea.Cmd {
	for i := range h.inputs {
		h.inputs[i].Blur()
	}
	return h.inputs[h.focus].Focus()
}

func (h *hostModal) entry() sshconfig.NewHostEntry {
	return sshconfig.NewHostEntry{
		Host:         strings.TrimSpace(h.inputs[0].Value()),
		HostName:     strings.TrimSpace(h.inputs[1].Value()),
		User:         strings.TrimSpace(h.inputs[2].Value()),
		Port:         strings.TrimSpace(h.inputs[3].Value()),
		IdentityFile: strings.TrimSpace(h.inputs[4].Value()),
	}
}

// update retourne (cmd, cancelled, savedEntry).
func (h *hostModal) update(msg tea.Msg) (tea.Cmd, bool, *sshconfig.NewHostEntry) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			return nil, true, nil

		case "tab", "down":
			h.errMsg = ""
			h.focus = (h.focus + 1) % h.editableCount()
			return h.focusCurrent(), false, nil

		case "shift+tab", "up":
			h.errMsg = ""
			n := h.editableCount()
			h.focus = (h.focus - 1 + n) % n
			return h.focusCurrent(), false, nil

		case "enter":
			h.errMsg = ""
			if h.focus < h.editableCount()-1 {
				if h.focus == 0 && strings.TrimSpace(h.inputs[0].Value()) == "" {
					h.errMsg = "l'alias Host est requis"
					return nil, false, nil
				}
				if h.focus == 1 && strings.TrimSpace(h.inputs[1].Value()) == "" {
					h.errMsg = "le HostName est requis"
					return nil, false, nil
				}
				h.focus++
				return h.focusCurrent(), false, nil
			}
			entry := h.entry()
			if err := entry.Validate(); err != nil {
				h.errMsg = err.Error()
				return nil, false, nil
			}
			return nil, false, &entry
		}
	}

	var cmd tea.Cmd
	h.inputs[h.focus], cmd = h.inputs[h.focus].Update(msg)
	return cmd, false, nil
}

func (h *hostModal) view(maxWidth int) string {
	modalW := 66
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(46, maxWidth-6)
	}

	labels := []string{
		"Alias Host",
		"Serveur (HostName)",
		"Utilisateur (User)",
		"Port",
	}
	if h.customID {
		labels = append(labels, "Clé (IdentityFile)")
	}

	var b strings.Builder
	b.WriteString(appTitleStyle.Render(" Ajouter à ~/.ssh/config ") + "  " + hostNameStyle.Render(h.keyName) + "\n")
	if !h.customID {
		if len(h.existingHosts) == 0 {
			b.WriteString(mutedStyle.Render("Aucun hôte déjà lié à cette clé.") + "\n")
		} else {
			lbl := "hôtes déjà liés"
			if len(h.existingHosts) == 1 {
				lbl = "hôte déjà lié"
			}
			b.WriteString(mutedStyle.Render(fmt.Sprintf("%d %s : %s", len(h.existingHosts), lbl, truncate(strings.Join(h.existingHosts, ", "), modalW-24))) + "\n")
		}
	}
	b.WriteString("\n")

	for i, lbl := range labels {
		if i == h.focus {
			b.WriteString(sectionTitleStyle.Render(lbl) + "\n")
		} else {
			b.WriteString(mutedStyle.Render(lbl) + "\n")
		}
		b.WriteString(h.inputs[i].View() + "\n")
		if i < len(labels)-1 {
			b.WriteString("\n")
		}
	}

	previewEntry := h.entry()
	if previewEntry.Host == "" {
		previewEntry.Host = "<alias>"
	}
	if previewEntry.HostName == "" {
		previewEntry.HostName = "<serveur>"
	}
	b.WriteString("\n" + mutedStyle.Render("Aperçu ~/.ssh/config :") + "\n")
	b.WriteString(pubKeyBoxStyle.Width(modalW-10).Render(strings.TrimRight(previewEntry.FormatBlock(), "\n")) + "\n")

	if h.errMsg != "" {
		b.WriteString("\n" + dangerStyle.Render("✗ "+h.errMsg) + "\n")
	}

	enterDesc := "suivant"
	if h.focus == h.editableCount()-1 {
		enterDesc = "enregistrer"
	}
	b.WriteString("\n" + helpPair("Tab/↑↓", "champ") + "  " + helpPair("Entrée", enterDesc) + "  " + helpPair("Esc", "annuler"))
	return modalStyle.Padding(1, 3).Width(modalW).Render(b.String())
}

var _ = lipgloss.NewStyle
