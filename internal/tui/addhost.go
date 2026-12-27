package tui

import (
	"fmt"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type hostModal struct {
	keyName        string
	editingOldHost string // non vide en mode édition sur place
	existingHosts  []string
	sshDir         string
	inputs         []textinput.Model // 0: Host, 1: HostName, 2: User, 3: Port, 4: IdentityFile, 5: ProxyJump
	editableFields int               // 4 (depuis clé), 5 (ajout générique), 6 (édition complète)
	focus          int
	errMsg         string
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
	m := buildHostModal(k.Name, sshDir, 4, sshconfig.NewHostEntry{IdentityFile: idFile})
	m.existingHosts = existing
	return m
}

func newHostModalGeneric(defaultKeyName, sshDir string) hostModal {
	idFile := "~/.ssh/id_ed25519"
	if defaultKeyName != "" {
		idFile = "~/.ssh/" + defaultKeyName
	}
	return buildHostModal("Nouvel hôte", sshDir, 5, sshconfig.NewHostEntry{IdentityFile: idFile})
}

func newEditHostModal(h sshconfig.HostEntry, sshDir string) hostModal {
	idFile := ""
	if len(h.IdentityFiles) > 0 {
		idFile = h.IdentityFiles[0]
	}
	m := buildHostModal(h.Host, sshDir, 6, sshconfig.NewHostEntry{
		Host:         h.Host,
		HostName:     h.HostName,
		User:         h.User,
		Port:         h.Port,
		IdentityFile: idFile,
		ProxyJump:    h.ProxyJump,
	})
	m.editingOldHost = h.Host
	return m
}

func buildHostModal(title, sshDir string, editableFields int, initVal sshconfig.NewHostEntry) hostModal {
	hostIn := textinput.New()
	hostIn.Placeholder = "ex: prod-api ou github-work"
	hostIn.SetValue(initVal.Host)
	hostIn.CharLimit = 64
	hostIn.Width = 42
	hostIn.Prompt = "› "
	hostIn.Focus()

	hostNameIn := textinput.New()
	hostNameIn.Placeholder = "ex: github.com ou 10.0.0.42"
	hostNameIn.SetValue(initVal.HostName)
	hostNameIn.CharLimit = 128
	hostNameIn.Width = 42
	hostNameIn.Prompt = "› "

	userIn := textinput.New()
	userIn.Placeholder = "ex: git, ubuntu (optionnel)"
	userIn.SetValue(initVal.User)
	userIn.CharLimit = 64
	userIn.Width = 42
	userIn.Prompt = "› "

	portIn := textinput.New()
	portIn.Placeholder = "22 (optionnel)"
	portIn.SetValue(initVal.Port)
	portIn.CharLimit = 5
	portIn.Width = 14
	portIn.Prompt = "› "

	idIn := textinput.New()
	idIn.Placeholder = "~/.ssh/id_ed25519 (optionnel)"
	idIn.SetValue(initVal.IdentityFile)
	idIn.CharLimit = 128
	idIn.Width = 42
	idIn.Prompt = "› "

	jumpIn := textinput.New()
	jumpIn.Placeholder = "ex: bastion (optionnel)"
	jumpIn.SetValue(initVal.ProxyJump)
	jumpIn.CharLimit = 128
	jumpIn.Width = 42
	jumpIn.Prompt = "› "

	return hostModal{
		keyName:        title,
		sshDir:         sshDir,
		inputs:         []textinput.Model{hostIn, hostNameIn, userIn, portIn, idIn, jumpIn},
		editableFields: editableFields,
		focus:          0,
	}
}

func (h hostModal) isEditing() bool {
	return h.editingOldHost != ""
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
		ProxyJump:    strings.TrimSpace(h.inputs[5].Value()),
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
			h.focus = (h.focus + 1) % h.editableFields
			return h.focusCurrent(), false, nil

		case "shift+tab", "up":
			h.errMsg = ""
			h.focus = (h.focus - 1 + h.editableFields) % h.editableFields
			return h.focusCurrent(), false, nil

		case "enter":
			h.errMsg = ""
			if h.focus < h.editableFields-1 {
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
			if !h.isEditing() {
				if err := entry.Validate(); err != nil {
					h.errMsg = err.Error()
					return nil, false, nil
				}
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

	allLabels := []string{
		"Alias Host",
		"Serveur (HostName)",
		"Utilisateur (User)",
		"Port",
		"Clé (IdentityFile)",
		"Rebond (ProxyJump)",
	}
	labels := allLabels[:h.editableFields]

	badge := " Ajouter à ~/.ssh/config "
	if h.isEditing() {
		badge = " Éditer ~/.ssh/config "
	}

	var b strings.Builder
	b.WriteString(appTitleStyle.Render(badge) + "  " + hostNameStyle.Render(h.keyName) + "\n")
	if h.editableFields == 4 {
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
	if h.focus == h.editableFields-1 {
		enterDesc = "enregistrer"
	}
	b.WriteString("\n" + helpPair("Tab/↑↓", "champ") + "  " + helpPair("Entrée", enterDesc) + "  " + helpPair("Esc", "annuler"))
	return modalStyle.Padding(1, 3).Width(modalW).Render(b.String())
}
