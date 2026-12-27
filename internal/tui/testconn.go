package tui

import (
	"fmt"
	"gossh/internal/sshkeys"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type testStep int

const (
	testPickHost testStep = iota
	testDirectInput
	testRunning
	testResultView
)

type testConnFinishedMsg struct {
	targetLabel string
	result      sshkeys.TestResult
}

type testModal struct {
	key            sshkeys.KeyInfo
	hosts          []sshkeys.ConnectTarget
	step           testStep
	directHostOnly bool // true quand lancé directement sur un hôte depuis Hôtes / Serveurs
	cursor         int
	focusPort      bool
	targetInput    textinput.Model
	portInput      textinput.Model
	lastTarget     string
	lastHost       string // HostName réel (si connu via ~/.ssh/config) pour purge known_hosts
	lastPort       string
	lastIsAlias    bool
	lastLabel      string
	result         sshkeys.TestResult
	errMsg         string
}

func makeTestInputs() (textinput.Model, textinput.Model) {
	targetIn := textinput.New()
	targetIn.Placeholder = "ex: git@github.com ou ubuntu@10.0.0.5"
	targetIn.CharLimit = 128
	targetIn.Width = 44
	targetIn.Prompt = "› "

	portIn := textinput.New()
	portIn.Placeholder = "22"
	portIn.CharLimit = 5
	portIn.Width = 10
	portIn.Prompt = "› "
	return targetIn, portIn
}

func newTestModal(k sshkeys.KeyInfo) testModal {
	hosts := k.ConcreteHosts()
	targetIn, portIn := makeTestInputs()

	step := testPickHost
	if len(hosts) == 0 {
		step = testDirectInput
		targetIn.Focus()
	}

	return testModal{
		key:         k,
		hosts:       hosts,
		step:        step,
		cursor:      0,
		targetInput: targetIn,
		portInput:   portIn,
	}
}

func newTestModalForHost(alias, hostName, port string) (testModal, tea.Cmd) {
	targetIn, portIn := makeTestInputs()
	tm := testModal{
		key:            sshkeys.KeyInfo{Name: alias},
		directHostOnly: true,
		targetInput:    targetIn,
		portInput:      portIn,
		lastHost:       hostName,
	}
	cmd := tm.startTest(alias, port, true, alias)
	return tm, cmd
}

func (t *testModal) focusCurrent() tea.Cmd {
	t.targetInput.Blur()
	t.portInput.Blur()
	if t.step != testDirectInput {
		return nil
	}
	if t.focusPort {
		return t.portInput.Focus()
	}
	return t.targetInput.Focus()
}

func (t *testModal) startTest(target, port string, isAlias bool, label string) tea.Cmd {
	t.lastTarget = target
	t.lastPort = port
	t.lastIsAlias = isAlias
	t.lastLabel = label
	t.step = testRunning
	k := t.key
	return func() tea.Msg {
		res := sshkeys.TestConnection(k, target, port, isAlias)
		return testConnFinishedMsg{
			targetLabel: label,
			result:      res,
		}
	}
}

func (t *testModal) setResult(res sshkeys.TestResult) {
	t.result = res
	t.step = testResultView
}

// update retourne (cmd, cancelled).
func (t *testModal) update(msg tea.Msg) (tea.Cmd, bool) {
	if t.step == testRunning {
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "esc" {
			return nil, true
		}
		return nil, false
	}

	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			t.errMsg = ""
			switch t.step {
			case testResultView:
				if t.directHostOnly {
					return nil, true
				}
				if len(t.hosts) > 0 {
					t.step = testPickHost
				} else {
					t.step = testDirectInput
				}
				return t.focusCurrent(), false
			case testDirectInput:
				if len(t.hosts) > 0 {
					t.step = testPickHost
					t.focusPort = false
					return t.focusCurrent(), false
				}
				return nil, true
			default:
				return nil, true
			}
		}

		if t.step == testResultView {
			switch keyMsg.String() {
			case "r", "enter":
				return t.startTest(t.lastTarget, t.lastPort, t.lastIsAlias, t.lastLabel), false
			case "x":
				if t.result.HostKeyFailed {
					targets := []string{t.lastTarget}
					if t.lastHost != "" {
						targets = append(targets, t.lastHost)
					}
					if _, err := sshkeys.PurgeKnownHost(targets, t.lastPort); err != nil {
						t.errMsg = err.Error()
						return nil, false
					}
					t.errMsg = ""
					return t.startTest(t.lastTarget, t.lastPort, t.lastIsAlias, t.lastLabel), false
				}
			case "q":
				return nil, true
			}
			return nil, false
		}

		if t.step == testPickHost {
			total := len(t.hosts)
			if t.key.HasPrivate {
				total++
			}
			switch keyMsg.String() {
			case "up", "k":
				if t.cursor > 0 {
					t.cursor--
				}
				return nil, false
			case "down", "j":
				if t.cursor < total-1 {
					t.cursor++
				}
				return nil, false
			case "enter":
				if t.cursor >= 0 && t.cursor < len(t.hosts) {
					h := t.hosts[t.cursor]
					t.lastHost = h.HostName
					return t.startTest(h.Alias, h.Port, true, h.Alias), false
				}
				if t.key.HasPrivate {
					t.step = testDirectInput
					t.focusPort = false
					t.errMsg = ""
					return t.focusCurrent(), false
				}
				return nil, false
			}
			return nil, false
		}

		// testDirectInput
		switch keyMsg.String() {
		case "tab", "shift+tab", "up", "down":
			t.focusPort = !t.focusPort
			return t.focusCurrent(), false
		case "enter":
			t.errMsg = ""
			if !t.key.HasPrivate {
				t.errMsg = "clé privée absente : test direct impossible"
				return nil, false
			}
			target := strings.TrimSpace(t.targetInput.Value())
			if target == "" {
				t.errMsg = "indique une cible (ex: git@github.com)"
				t.focusPort = false
				return t.focusCurrent(), false
			}
			if strings.ContainsAny(target, " \t") {
				t.errMsg = "la cible ne doit pas contenir d'espaces"
				t.focusPort = false
				return t.focusCurrent(), false
			}
			port := strings.TrimSpace(t.portInput.Value())
			if port != "" {
				p, err := strconv.Atoi(port)
				if err != nil || p < 1 || p > 65535 {
					t.errMsg = "port invalide (1-65535)"
					t.focusPort = true
					return t.focusCurrent(), false
				}
			}
			label := target
			if port != "" && port != "22" {
				label += ":" + port
			}
			return t.startTest(target, port, false, label), false
		}
	}

	if t.step == testDirectInput {
		var cmd tea.Cmd
		if t.focusPort {
			t.portInput, cmd = t.portInput.Update(msg)
		} else {
			t.targetInput, cmd = t.targetInput.Update(msg)
		}
		return cmd, false
	}

	return nil, false
}

func (t *testModal) view(maxWidth int) string {
	modalW := 66
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(46, maxWidth-6)
	}

	var b strings.Builder
	b.WriteString(appTitleStyle.Render(" Test de connexion SSH ") + "  " + hostNameStyle.Render(t.key.Name) + "\n\n")

	switch t.step {
	case testRunning:
		b.WriteString(sectionTitleStyle.Render("Test en cours vers "+t.lastLabel+"...") + "\n\n")
		b.WriteString(mutedStyle.Render("Vérification non-interactive (BatchMode=yes, timeout 8s).") + "\n")
		b.WriteString("\n" + helpPair("Esc", "fermer"))

	case testResultView:
		ms := t.result.Duration.Round(time.Millisecond)
		b.WriteString(labelStyle.Render("Cible") + hostNameStyle.Render(t.lastLabel) + "  " + mutedStyle.Render(fmt.Sprintf("(%s)", ms)) + "\n\n")
		if t.result.OK {
			b.WriteString(successStyle.Render("✓ "+t.result.Summary) + "\n")
		} else {
			b.WriteString(dangerStyle.Render("✗ "+t.result.Summary) + "\n")
		}
		if t.result.Details != "" {
			b.WriteString("\n" + pubKeyBoxStyle.Width(modalW-8).Render(t.result.Details) + "\n")
		}
		if t.errMsg != "" {
			b.WriteString("\n" + dangerStyle.Render("✗ "+t.errMsg) + "\n")
		}
		escLabel := "retour"
		if t.directHostOnly {
			escLabel = "fermer"
		}
		if t.result.HostKeyFailed {
			b.WriteString("\n" + warningStyle.Render("→ Empreinte hôte modifiée : appuie sur [x] pour purger known_hosts et retester") + "\n")
			b.WriteString("\n" + helpPair("x", "purger & retester") + "  " + helpPair("r/Entrée", "retester") + "  " + helpPair("Esc", escLabel))
		} else {
			b.WriteString("\n" + helpPair("r/Entrée", "retester") + "  " + helpPair("Esc", escLabel))
		}

	case testPickHost:
		b.WriteString(lipgloss.NewStyle().Bold(true).Render("Choisis un hôte à tester") + "\n")
		b.WriteString(mutedStyle.Render("Test rapide sans ouvrir de shell (fonctionne aussi pour GitHub/GitLab).") + "\n\n")

		for i, h := range t.hosts {
			cursor := "  "
			nameStyle := normalItemStyle
			if i == t.cursor {
				cursor = "▸ "
				nameStyle = selectedItemStyle
			}
			target := formatTarget(h.User, h.HostName, h.Port)
			b.WriteString(nameStyle.Render(fmt.Sprintf("%s%s", cursor, h.Alias)) +
				mutedStyle.Render(" → ") + keyTypeBadgeStyle.Render(target) + "\n")
		}
		if t.key.HasPrivate {
			idx := len(t.hosts)
			cursor := "  "
			itemStyle := mutedStyle
			if t.cursor == idx {
				cursor = "▸ "
				itemStyle = selectedItemStyle
			}
			b.WriteString("\n" + itemStyle.Render(cursor+"+ Autre serveur (ex: git@github.com)") + "\n")
		}
		b.WriteString("\n" + helpPair("↑/↓", "choisir") + "  " + helpPair("Entrée", "tester") + "  " + helpPair("Esc", "annuler"))

	case testDirectInput:
		if !t.key.HasPrivate {
			b.WriteString(dangerStyle.Render("✗ Clé privée absente") + "\n")
			b.WriteString(mutedStyle.Render("Aucun hôte ~/.ssh/config lié et pas de clé privée locale.") + "\n\n")
			b.WriteString(helpPair("Esc", "fermer"))
		} else {
			b.WriteString(lipgloss.NewStyle().Bold(true).Render("Tester l'authentification vers un serveur") + "\n")
			b.WriteString(mutedStyle.Render("Vérifie si cette clé est reconnue (ex: git@github.com, user@serveur).") + "\n\n")

			targetLabel := "Cible (user@host)"
			portLabel := "Port (optionnel)"
			if !t.focusPort {
				targetLabel = sectionTitleStyle.Render(targetLabel)
				portLabel = mutedStyle.Render(portLabel)
			} else {
				targetLabel = mutedStyle.Render(targetLabel)
				portLabel = sectionTitleStyle.Render(portLabel)
			}
			b.WriteString(targetLabel + "\n")
			b.WriteString(t.targetInput.View() + "\n\n")
			b.WriteString(portLabel + "\n")
			b.WriteString(t.portInput.View() + "\n")

			if t.errMsg != "" {
				b.WriteString("\n" + dangerStyle.Render("✗ "+t.errMsg) + "\n")
			}

			escDesc := "annuler"
			if len(t.hosts) > 0 {
				escDesc = "retour"
			}
			b.WriteString("\n" + helpPair("Tab", "champ") + "  " + helpPair("Entrée", "tester") + "  " + helpPair("Esc", escDesc))
		}
	}

	return modalStyle.Width(modalW).Render(b.String())
}
