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

type tunnelStep int

const (
	tunnelPickHost tunnelStep = iota
	tunnelForm
)

type tunnelModal struct {
	keyName   string
	privPath  string
	hasPriv   bool
	hosts     []sshkeys.ConnectTarget
	step      tunnelStep
	cursor    int
	alias     string // non vide si on utilise un alias ~/.ssh/config
	useDirect bool

	// Champs du formulaire :
	// Si useDirect == false : [0]=localPort, [1]=remoteHost, [2]=remotePort
	// Si useDirect == true  : [0]=target(user@host), [1]=sshPort, [2]=localPort, [3]=remoteHost, [4]=remotePort
	targetIn     textinput.Model
	sshPortIn    textinput.Model
	localPortIn  textinput.Model
	remoteHostIn textinput.Model
	remotePortIn textinput.Model
	focus        int
	errMsg       string
}

type tunnelLaunch struct {
	label string
	cmd   *exec.Cmd
}

func baseTunnelInputs() (targetIn, sshPortIn, localPortIn, remoteHostIn, remotePortIn textinput.Model) {
	targetIn = textinput.New()
	targetIn.Placeholder = "ex: ubuntu@10.0.0.42"
	targetIn.CharLimit = 128
	targetIn.Width = 42
	targetIn.Prompt = "› "

	sshPortIn = textinput.New()
	sshPortIn.Placeholder = "22"
	sshPortIn.CharLimit = 5
	sshPortIn.Width = 10
	sshPortIn.Prompt = "› "

	localPortIn = textinput.New()
	localPortIn.Placeholder = "ex: 5432 ou 8080"
	localPortIn.CharLimit = 5
	localPortIn.Width = 18
	localPortIn.Prompt = "› "

	remoteHostIn = textinput.New()
	remoteHostIn.Placeholder = "localhost"
	remoteHostIn.SetValue("localhost")
	remoteHostIn.CharLimit = 128
	remoteHostIn.Width = 32
	remoteHostIn.Prompt = "› "

	remotePortIn = textinput.New()
	remotePortIn.Placeholder = "même que port local si vide"
	remotePortIn.CharLimit = 5
	remotePortIn.Width = 30
	remotePortIn.Prompt = "› "

	return
}

func newTunnelModalForHost(alias string) tunnelModal {
	tIn, spIn, lpIn, rhIn, rpIn := baseTunnelInputs()
	lpIn.Focus()
	return tunnelModal{
		step:         tunnelForm,
		alias:        alias,
		useDirect:    false,
		targetIn:     tIn,
		sshPortIn:    spIn,
		localPortIn:  lpIn,
		remoteHostIn: rhIn,
		remotePortIn: rpIn,
		focus:        0,
	}
}

func newTunnelModalForKey(k sshkeys.KeyInfo) tunnelModal {
	tIn, spIn, lpIn, rhIn, rpIn := baseTunnelInputs()
	hosts := k.ConcreteHosts()

	step := tunnelPickHost
	useDirect := false
	if len(hosts) == 0 {
		step = tunnelForm
		useDirect = true
		tIn.Focus()
	}

	return tunnelModal{
		keyName:      k.Name,
		privPath:     k.PrivPath,
		hasPriv:      k.HasPrivate,
		hosts:        hosts,
		step:         step,
		useDirect:    useDirect,
		targetIn:     tIn,
		sshPortIn:    spIn,
		localPortIn:  lpIn,
		remoteHostIn: rhIn,
		remotePortIn: rpIn,
		focus:        0,
	}
}

func (t *tunnelModal) activeInputs() []*textinput.Model {
	if t.useDirect {
		return []*textinput.Model{&t.targetIn, &t.sshPortIn, &t.localPortIn, &t.remoteHostIn, &t.remotePortIn}
	}
	return []*textinput.Model{&t.localPortIn, &t.remoteHostIn, &t.remotePortIn}
}

func (t *tunnelModal) focusCurrent() tea.Cmd {
	for _, in := range []*textinput.Model{&t.targetIn, &t.sshPortIn, &t.localPortIn, &t.remoteHostIn, &t.remotePortIn} {
		in.Blur()
	}
	if t.step != tunnelForm {
		return nil
	}
	ins := t.activeInputs()
	if t.focus < 0 || t.focus >= len(ins) {
		t.focus = 0
	}
	return ins[t.focus].Focus()
}

func (t *tunnelModal) update(msg tea.Msg) (tea.Cmd, bool, *tunnelLaunch) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			t.errMsg = ""
			if t.step == tunnelForm && len(t.hosts) > 0 {
				t.step = tunnelPickHost
				t.alias = ""
				t.useDirect = false
				t.focus = 0
				return t.focusCurrent(), false, nil
			}
			return nil, true, nil
		}

		if t.step == tunnelPickHost {
			total := len(t.hosts)
			if t.hasPriv {
				total++
			}
			switch keyMsg.String() {
			case "up", "k":
				if t.cursor > 0 {
					t.cursor--
				}
				return nil, false, nil
			case "down", "j":
				if t.cursor < total-1 {
					t.cursor++
				}
				return nil, false, nil
			case "enter":
				if t.cursor < len(t.hosts) {
					t.alias = t.hosts[t.cursor].Alias
					t.useDirect = false
				} else {
					t.alias = ""
					t.useDirect = true
				}
				t.step = tunnelForm
				t.focus = 0
				t.errMsg = ""
				return t.focusCurrent(), false, nil
			}
			return nil, false, nil
		}

		ins := t.activeInputs()
		switch keyMsg.String() {
		case "tab", "down":
			t.errMsg = ""
			t.focus = (t.focus + 1) % len(ins)
			return t.focusCurrent(), false, nil
		case "shift+tab", "up":
			t.errMsg = ""
			t.focus = (t.focus - 1 + len(ins)) % len(ins)
			return t.focusCurrent(), false, nil
		case "enter":
			t.errMsg = ""
			if t.focus < len(ins)-1 {
				t.focus++
				return t.focusCurrent(), false, nil
			}
			launch, err := t.buildLaunch()
			if err != nil {
				t.errMsg = err.Error()
				return nil, false, nil
			}
			return nil, false, launch
		}
	}

	if t.step == tunnelForm {
		ins := t.activeInputs()
		if t.focus >= 0 && t.focus < len(ins) {
			var cmd tea.Cmd
			*ins[t.focus], cmd = ins[t.focus].Update(msg)
			return cmd, false, nil
		}
	}
	return nil, false, nil
}

func validatePort(s string, allowEmpty bool) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		if allowEmpty {
			return "", nil
		}
		return "", fmt.Errorf("port requis")
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("port invalide : %q (1-65535)", s)
	}
	return s, nil
}

func (t *tunnelModal) buildLaunch() (*tunnelLaunch, error) {
	localPort, err := validatePort(t.localPortIn.Value(), false)
	if err != nil {
		return nil, fmt.Errorf("port local : %w", err)
	}
	remoteHost := strings.TrimSpace(t.remoteHostIn.Value())
	if remoteHost == "" {
		remoteHost = "localhost"
	}
	if strings.ContainsAny(remoteHost, " \t:") {
		return nil, fmt.Errorf("hôte distant invalide")
	}
	remotePort, err := validatePort(t.remotePortIn.Value(), true)
	if err != nil {
		return nil, fmt.Errorf("port distant : %w", err)
	}
	if remotePort == "" {
		remotePort = localPort
	}

	if !t.useDirect {
		cmd := sshkeys.SSHTunnelCmd("", t.alias, "", "", localPort, remoteHost, remotePort)
		return &tunnelLaunch{
			label: fmt.Sprintf("%s -> localhost:%s → %s:%s", t.alias, localPort, remoteHost, remotePort),
			cmd:   cmd,
		}, nil
	}

	if !t.hasPriv {
		return nil, fmt.Errorf("clé privée absente : tunnel direct impossible")
	}
	target := strings.TrimSpace(t.targetIn.Value())
	if target == "" || strings.ContainsAny(target, " \t") {
		return nil, fmt.Errorf("cible SSH invalide (ex: user@serveur)")
	}
	sshPort, err := validatePort(t.sshPortIn.Value(), true)
	if err != nil {
		return nil, fmt.Errorf("port SSH : %w", err)
	}
	cmd := sshkeys.SSHTunnelCmd(t.privPath, "", target, sshPort, localPort, remoteHost, remotePort)
	return &tunnelLaunch{
		label: fmt.Sprintf("%s -> localhost:%s → %s:%s", target, localPort, remoteHost, remotePort),
		cmd:   cmd,
	}, nil
}

func (t *tunnelModal) view(maxWidth int) string {
	modalW := 66
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(46, maxWidth-6)
	}

	headerTarget := t.alias
	if headerTarget == "" {
		headerTarget = t.keyName
	}

	var b strings.Builder
	b.WriteString(appTitleStyle.Render(" Tunnel SSH (-L) ") + "  " + hostNameStyle.Render(headerTarget) + "\n\n")

	if t.step == tunnelPickHost {
		b.WriteString(lipgloss.NewStyle().Bold(true).Render("Choisis le serveur pour le tunnel") + "\n")
		b.WriteString(mutedStyle.Render("Redirige un port local vers un service distant (DB, Redis, API...).") + "\n\n")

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
		if t.hasPriv {
			idx := len(t.hosts)
			cursor := "  "
			itemStyle := mutedStyle
			if t.cursor == idx {
				cursor = "▸ "
				itemStyle = selectedItemStyle
			}
			b.WriteString("\n" + itemStyle.Render(cursor+"+ Autre serveur (user@host)") + "\n")
		}
		b.WriteString("\n" + helpPair("↑/↓", "choisir") + "  " + helpPair("Entrée", "configurer") + "  " + helpPair("Esc", "annuler"))
		return modalStyle.Padding(1, 3).Width(modalW).Render(b.String())
	}

	if t.useDirect && !t.hasPriv {
		b.WriteString(dangerStyle.Render("✗ Clé privée absente") + "\n")
		b.WriteString(mutedStyle.Render("Aucun hôte ~/.ssh/config lié et pas de clé privée locale.") + "\n\n")
		b.WriteString(helpPair("Esc", "fermer"))
		return modalStyle.Padding(1, 3).Width(modalW).Render(b.String())
	}

	var labels []string
	if t.useDirect {
		labels = []string{"Serveur SSH (user@host)", "Port SSH", "Port local", "Hôte distant", "Port distant"}
	} else {
		labels = []string{"Port local (sur ta machine)", "Hôte distant (vu depuis le serveur)", "Port distant"}
	}

	ins := t.activeInputs()
	for i, lbl := range labels {
		if i == t.focus {
			b.WriteString(sectionTitleStyle.Render(lbl) + "\n")
		} else {
			b.WriteString(mutedStyle.Render(lbl) + "\n")
		}
		b.WriteString(ins[i].View() + "\n")
		if i < len(labels)-1 {
			b.WriteString("\n")
		}
	}

	// Aperçu commande
	lp := strings.TrimSpace(t.localPortIn.Value())
	if lp == "" {
		lp = "<local>"
	}
	rh := strings.TrimSpace(t.remoteHostIn.Value())
	if rh == "" {
		rh = "localhost"
	}
	rp := strings.TrimSpace(t.remotePortIn.Value())
	if rp == "" {
		rp = lp
	}
	dest := t.alias
	if t.useDirect {
		dest = strings.TrimSpace(t.targetIn.Value())
		if dest == "" {
			dest = "<user@host>"
		}
	}
	preview := fmt.Sprintf("ssh -N -L %s:%s:%s %s", lp, rh, rp, dest)
	b.WriteString("\n" + mutedStyle.Render("Commande : ") + fingerprintStyle.Render(truncate(preview, modalW-18)) + "\n")
	b.WriteString(mutedStyle.Render("Astuce   : Ctrl+C dans le tunnel pour le fermer et revenir ici.") + "\n")

	if t.errMsg != "" {
		b.WriteString("\n" + dangerStyle.Render("✗ "+t.errMsg) + "\n")
	}

	enterDesc := "suivant"
	if t.focus == len(ins)-1 {
		enterDesc = "ouvrir le tunnel"
	}
	escDesc := "annuler"
	if len(t.hosts) > 0 {
		escDesc = "retour"
	}
	b.WriteString("\n" + helpPair("Tab/↑↓", "champ") + "  " + helpPair("Entrée", enterDesc) + "  " + helpPair("Esc", escDesc))
	return modalStyle.Padding(1, 3).Width(modalW).Render(b.String())
}
