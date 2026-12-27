package tui

import (
	"fmt"
	"gossh/internal/tunnelstore"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type multiTunnelResult struct {
	oldName string // non vide en mode édition
	profile tunnelstore.TunnelProfile
	launch  bool // true = enregistrer + lancer le tunnel, false = enregistrer seulement
}

type multiTunnelModal struct {
	oldName  string
	inputs   []textinput.Model // 0: Name, 1: Host, 2: LocalPort, 3: RemoteHost, 4: RemotePort
	forwards []tunnelstore.ForwardRule
	focus    int
	errMsg   string
	editOnly bool
}

func newMultiTunnelModal(defaultHost string) multiTunnelModal {
	return buildMultiTunnelModal("", defaultHost, nil, false)
}

func newEditMultiTunnelModal(p tunnelstore.TunnelProfile) multiTunnelModal {
	copied := append([]tunnelstore.ForwardRule(nil), p.Forwards...)
	m := buildMultiTunnelModal(p.Name, p.Host, copied, true)
	m.oldName = p.Name
	return m
}

func buildMultiTunnelModal(name, host string, forwards []tunnelstore.ForwardRule, editOnly bool) multiTunnelModal {
	nameIn := textinput.New()
	nameIn.Placeholder = "ex: Stack Prod (optionnel)"
	nameIn.SetValue(name)
	nameIn.CharLimit = 64
	nameIn.Width = 42
	nameIn.Prompt = "› "

	hostIn := textinput.New()
	hostIn.Placeholder = "ex: prod-api ou ubuntu@10.0.0.5"
	hostIn.SetValue(host)
	hostIn.CharLimit = 128
	hostIn.Width = 42
	hostIn.Prompt = "› "

	localIn := textinput.New()
	localIn.Placeholder = "ex: 5432 (vide + Entrée pour lancer)"
	localIn.CharLimit = 5
	localIn.Width = 38
	localIn.Prompt = "› "

	remoteHostIn := textinput.New()
	remoteHostIn.Placeholder = "localhost"
	remoteHostIn.SetValue("localhost")
	remoteHostIn.CharLimit = 128
	remoteHostIn.Width = 30
	remoteHostIn.Prompt = "› "

	remotePortIn := textinput.New()
	remotePortIn.Placeholder = "même que port local si vide"
	remotePortIn.CharLimit = 5
	remotePortIn.Width = 30
	remotePortIn.Prompt = "› "

	focus := 1
	if host != "" {
		focus = 2 // directement sur Port local pour un lancement ultra rapide !
	}

	inputs := []textinput.Model{nameIn, hostIn, localIn, remoteHostIn, remotePortIn}
	inputs[focus].Focus()

	return multiTunnelModal{
		inputs:   inputs,
		forwards: forwards,
		focus:    focus,
		editOnly: editOnly,
	}
}

func (m *multiTunnelModal) focusCurrent() tea.Cmd {
	for i := range m.inputs {
		m.inputs[i].Blur()
	}
	return m.inputs[m.focus].Focus()
}

func (m *multiTunnelModal) addPendingForward() error {
	lp, err := validatePort(m.inputs[2].Value(), false)
	if err != nil {
		return fmt.Errorf("port local : %w", err)
	}
	rh := strings.TrimSpace(m.inputs[3].Value())
	if rh == "" {
		rh = "localhost"
	}
	if strings.ContainsAny(rh, " \t:") {
		return fmt.Errorf("hôte distant invalide")
	}
	rp, err := validatePort(m.inputs[4].Value(), true)
	if err != nil {
		return fmt.Errorf("port distant : %w", err)
	}
	if rp == "" {
		rp = lp
	}

	rule := tunnelstore.ForwardRule{
		LocalPort:  lp,
		RemoteHost: rh,
		RemotePort: rp,
	}
	for _, existing := range m.forwards {
		if existing.LocalPort == rule.LocalPort {
			return fmt.Errorf("le port local %s est déjà utilisé dans ce multi-tunnel", rule.LocalPort)
		}
	}

	m.forwards = append(m.forwards, rule)
	m.inputs[2].SetValue("")
	m.inputs[4].SetValue("")
	m.focus = 2
	return nil
}

func (m *multiTunnelModal) buildResult(launch bool) (*multiTunnelResult, error) {
	// Si un port local est saisi en cours, on l'ajoute automatiquement avant de lancer !
	if strings.TrimSpace(m.inputs[2].Value()) != "" {
		if err := m.addPendingForward(); err != nil {
			return nil, err
		}
	}
	host := strings.TrimSpace(m.inputs[1].Value())
	if host == "" || strings.ContainsAny(host, " \t") {
		return nil, fmt.Errorf("serveur SSH requis (alias ~/.ssh/config ou user@host)")
	}
	if len(m.forwards) == 0 {
		return nil, fmt.Errorf("ajoute au moins un port local (ex: 5432)")
	}

	p := tunnelstore.TunnelProfile{
		Name:     strings.TrimSpace(m.inputs[0].Value()),
		Host:     host,
		Forwards: append([]tunnelstore.ForwardRule(nil), m.forwards...),
	}
	p.Name = p.AutoName()
	return &multiTunnelResult{
		oldName: m.oldName,
		profile: p,
		launch:  launch,
	}, nil
}

// update retourne (cmd, cancelled, *multiTunnelResult).
func (m *multiTunnelModal) update(msg tea.Msg) (tea.Cmd, bool, *multiTunnelResult) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			return nil, true, nil

		case "tab", "down":
			m.errMsg = ""
			m.focus = (m.focus + 1) % len(m.inputs)
			return m.focusCurrent(), false, nil

		case "shift+tab", "up":
			m.errMsg = ""
			m.focus = (m.focus - 1 + len(m.inputs)) % len(m.inputs)
			return m.focusCurrent(), false, nil

		case "ctrl+x":
			// Retire la dernière redirection de port ajoutée
			m.errMsg = ""
			if len(m.forwards) > 0 {
				m.forwards = m.forwards[:len(m.forwards)-1]
			}
			return nil, false, nil

		case "ctrl+s":
			m.errMsg = ""
			res, err := m.buildResult(!m.editOnly)
			if err != nil {
				m.errMsg = err.Error()
				return nil, false, nil
			}
			return nil, false, res

		case "enter":
			m.errMsg = ""
			// Sur Nom ou Serveur -> avance au champ suivant
			if m.focus < 2 {
				m.focus++
				return m.focusCurrent(), false, nil
			}
			// Sur Port local / Hôte distant / Port distant :
			// - Si Port local rempli -> ajoute le port à la liste (prêt pour empiler un suivant)
			// - Si Port local vide et déjà >= 1 port -> lance (ou sauvegarde en mode édition) !
			if strings.TrimSpace(m.inputs[2].Value()) != "" {
				if err := m.addPendingForward(); err != nil {
					m.errMsg = err.Error()
					return nil, false, nil
				}
				return m.focusCurrent(), false, nil
			}
			res, err := m.buildResult(!m.editOnly)
			if err != nil {
				m.errMsg = err.Error()
				return nil, false, nil
			}
			return nil, false, res
		}
	}

	var cmd tea.Cmd
	m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
	return cmd, false, nil
}

func (m *multiTunnelModal) view(maxWidth int) string {
	modalW := 68
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(48, maxWidth-6)
	}

	badge := " Multi-Tunnel SSH (-L) "
	if m.editOnly {
		badge = " Éditer le Tunnel "
	}

	labels := []string{
		"Nom du profil (optionnel)",
		"Serveur SSH (alias ~/.ssh/config ou user@host)",
		"Ajouter un port local",
		"Hôte distant",
		"Port distant",
	}

	var b strings.Builder
	b.WriteString(appTitleStyle.Render(badge) + "  " + mutedStyle.Render("~/.ssh/gossh.toml") + "\n\n")

	for i, lbl := range labels {
		if i == m.focus {
			b.WriteString(sectionTitleStyle.Render(lbl) + "\n")
		} else {
			b.WriteString(mutedStyle.Render(lbl) + "\n")
		}
		b.WriteString(m.inputs[i].View() + "\n")
	}

	// Liste des ports déjà empilés
	b.WriteString("\n" + sectionTitleStyle.Render(fmt.Sprintf("Ports configurés (%d)", len(m.forwards))) + "\n")
	if len(m.forwards) == 0 {
		b.WriteString("  " + mutedStyle.Render("Aucun port encore ajouté — saisis un port local puis Entrée") + "\n")
	} else {
		for i, r := range m.forwards {
			b.WriteString(fmt.Sprintf("  %s %s %s %s\n",
				mutedStyle.Render(fmt.Sprintf("%d.", i+1)),
				hostNameStyle.Render("localhost:"+r.LocalPort),
				mutedStyle.Render("→"),
				keyTypeBadgeStyle.Render(r.RemoteHost+":"+r.RemotePort),
			))
		}
	}

	// Aperçu commande SSH complète
	hostPreview := strings.TrimSpace(m.inputs[1].Value())
	if hostPreview == "" {
		hostPreview = "<serveur>"
	}
	if len(m.forwards) > 0 {
		parts := []string{"ssh -N"}
		for _, r := range m.forwards {
			parts = append(parts, "-L "+r.Spec())
		}
		parts = append(parts, hostPreview)
		b.WriteString("\n" + mutedStyle.Render("Commande : ") + fingerprintStyle.Render(truncate(strings.Join(parts, " "), modalW-18)) + "\n")
	}

	if m.errMsg != "" {
		b.WriteString("\n" + dangerStyle.Render("✗ "+m.errMsg) + "\n")
	}

	actionLabel := "lancer"
	if m.editOnly {
		actionLabel = "enregistrer"
	}
	b.WriteString("\n" + helpPair("Entrée", "+port / "+actionLabel) + "  " + helpPair("Ctrl+S", actionLabel) + "  " + helpPair("Ctrl+X", "-port") + "  " + helpPair("Esc", "annuler"))
	return modalStyle.Padding(1, 3).Width(modalW).Render(b.String())
}
