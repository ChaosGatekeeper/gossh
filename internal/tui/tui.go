package tui

import (
	"fmt"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type activeTab int

const (
	tabKeys activeTab = iota
	tabHosts
)

type uiMode int

const (
	modeBrowse uiMode = iota
	modeFilter
	modeActions
	modeHelp
	modeCreate
	modeDelete
	modeDeleteHost
	modeConnect
	modeTunnel
	modeAddHost
	modeDeploy
	modeTest
)

type toastKind int

const (
	toastNone toastKind = iota
	toastSuccess
	toastError
	toastInfo
)

type dataLoadedMsg struct {
	keys         []sshkeys.KeyInfo
	hosts        []sshconfig.HostEntry
	configExists bool
	sshDir       string
	selectKey    string
	selectHost   string
	err          error
}

type keyCreatedMsg struct {
	key *sshkeys.KeyInfo
	err error
}

type agentAddFinishedMsg struct {
	keyName string
	err     error
}

type passphraseFinishedMsg struct {
	keyName string
	err     error
}

type sshSessionFinishedMsg struct {
	keyName string
	label   string
	err     error
}

type tunnelFinishedMsg struct {
	label string
	err   error
}

type deployFinishedMsg struct {
	keyName string
	label   string
	err     error
}

type clearToastMsg struct {
	id int
}

type layoutGeometry struct {
	sideBySide  bool
	headerH     int
	bodyH       int
	leftOuterW  int
	rightOuterW int
	leftInnerW  int
	leftInnerH  int
	rightInnerW int
	rightInnerH int
	listStartY  int
	detailX     int
	detailY     int
}

type model struct {
	tab           activeTab
	mode          uiMode
	width         int
	height        int
	sshDir        string
	keys          []sshkeys.KeyInfo
	filteredKeys  []int
	keyCursor     int
	keyOffset     int
	hosts         []sshconfig.HostEntry
	configExists  bool
	filteredHosts []int
	hostCursor    int
	hostOffset    int
	filterInput   textinput.Model
	detailVP      viewport.Model
	wizard        createWizard
	palette       actionPalette
	connect       connectModal
	tunnel        tunnelModal
	addHost       hostModal
	deploy        deployModal
	testConn      testModal
	deleteYes     bool
	toast         string
	toastKind     toastKind
	toastID       int
	busy          bool
}

// Run lance l'interface interactive plein écran Bubble Tea avec support souris.
func Run() error {
	m := initialModel()
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := p.Run()
	return err
}

func initialModel() model {
	fi := textinput.New()
	fi.Placeholder = "filtrer..."
	fi.Prompt = "/ "
	fi.CharLimit = 64

	vp := viewport.New(40, 20)

	return model{
		tab:         tabKeys,
		mode:        modeBrowse,
		filterInput: fi,
		detailVP:    vp,
	}
}

func (m model) Init() tea.Cmd {
	return loadDataCmd("", "")
}

func loadDataCmd(selectKey, selectHost string) tea.Cmd {
	return func() tea.Msg {
		keys, sshDir, err := sshkeys.ListAll()
		if err != nil {
			return dataLoadedMsg{err: err}
		}
		_, home, err := sshkeys.SSHDir()
		if err != nil {
			return dataLoadedMsg{keys: keys, sshDir: sshDir, err: err}
		}
		hosts, configExists, _ := sshconfig.ListAllHosts(sshDir, home)
		return dataLoadedMsg{
			keys:         keys,
			hosts:        hosts,
			configExists: configExists,
			sshDir:       sshDir,
			selectKey:    selectKey,
			selectHost:   selectHost,
		}
	}
}

func createKeyCmd(opts sshkeys.CreateOptions) tea.Cmd {
	return func() tea.Msg {
		k, err := sshkeys.Create(opts)
		return keyCreatedMsg{key: k, err: err}
	}
}

func (m *model) setToast(kind toastKind, msg string) tea.Cmd {
	m.toast = msg
	m.toastKind = kind
	m.toastID++
	id := m.toastID
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg {
		return clearToastMsg{id: id}
	})
}

func (m model) computeLayout() layoutGeometry {
	headerH := 1
	footerH := 1
	if m.toastKind != toastNone && m.toast != "" {
		footerH = 2
	}

	bodyH := m.height - headerH - footerH - 2
	if bodyH < 8 {
		bodyH = 8
	}

	if m.width >= 82 {
		leftOuterW := max(30, min(40, m.width*34/100))
		rightOuterW := max(30, m.width-leftOuterW-1)
		return layoutGeometry{
			sideBySide:  true,
			headerH:     headerH,
			bodyH:       bodyH,
			leftOuterW:  leftOuterW,
			rightOuterW: rightOuterW,
			leftInnerW:  leftOuterW - 2,
			leftInnerH:  bodyH,
			rightInnerW: rightOuterW - 2,
			rightInnerH: bodyH,
			listStartY:  headerH + 4,
			detailX:     leftOuterW + 1,
			detailY:     headerH,
		}
	}

	topH := max(6, bodyH/2)
	botH := max(6, bodyH-topH)
	outerW := max(30, m.width)
	return layoutGeometry{
		sideBySide:  false,
		headerH:     headerH,
		bodyH:       bodyH,
		leftOuterW:  outerW,
		rightOuterW: outerW,
		leftInnerW:  outerW - 2,
		leftInnerH:  topH,
		rightInnerW: outerW - 2,
		rightInnerH: botH,
		listStartY:  headerH + 4,
		detailX:     0,
		detailY:     headerH + topH + 2,
	}
}

func (m *model) applyFilter(preserveKey, preserveHost string) {
	q := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))

	m.filteredKeys = m.filteredKeys[:0]
	for i, k := range m.keys {
		if q == "" || matchesKey(k, q) {
			m.filteredKeys = append(m.filteredKeys, i)
		}
	}
	if preserveKey != "" {
		for idx, ki := range m.filteredKeys {
			if m.keys[ki].Name == preserveKey {
				m.keyCursor = idx
				break
			}
		}
	}
	if m.keyCursor >= len(m.filteredKeys) {
		m.keyCursor = max(0, len(m.filteredKeys)-1)
	}

	m.filteredHosts = m.filteredHosts[:0]
	for i, h := range m.hosts {
		if q == "" || matchesHost(h, q) {
			m.filteredHosts = append(m.filteredHosts, i)
		}
	}
	if preserveHost != "" {
		for idx, hi := range m.filteredHosts {
			if m.hosts[hi].Host == preserveHost {
				m.hostCursor = idx
				break
			}
		}
	}
	if m.hostCursor >= len(m.filteredHosts) {
		m.hostCursor = max(0, len(m.filteredHosts)-1)
	}

	m.ensureCursorVisible()
}

func matchesKey(k sshkeys.KeyInfo, q string) bool {
	if strings.Contains(strings.ToLower(k.Name), q) ||
		strings.Contains(strings.ToLower(k.Type), q) ||
		strings.Contains(strings.ToLower(k.Comment), q) {
		return true
	}
	for _, u := range k.ConfigUsages {
		if strings.Contains(strings.ToLower(u.Host), q) ||
			strings.Contains(strings.ToLower(u.HostName), q) ||
			strings.Contains(strings.ToLower(u.User), q) {
			return true
		}
	}
	return false
}

func matchesHost(h sshconfig.HostEntry, q string) bool {
	return strings.Contains(strings.ToLower(h.Host), q) ||
		strings.Contains(strings.ToLower(h.HostName), q) ||
		strings.Contains(strings.ToLower(h.User), q) ||
		strings.Contains(strings.ToLower(h.PrimaryKeyName), q)
}

func (m model) selectedKey() (sshkeys.KeyInfo, bool) {
	if len(m.filteredKeys) == 0 || m.keyCursor < 0 || m.keyCursor >= len(m.filteredKeys) {
		return sshkeys.KeyInfo{}, false
	}
	return m.keys[m.filteredKeys[m.keyCursor]], true
}

func (m model) selectedHost() (sshconfig.HostEntry, bool) {
	if len(m.filteredHosts) == 0 || m.hostCursor < 0 || m.hostCursor >= len(m.filteredHosts) {
		return sshconfig.HostEntry{}, false
	}
	return m.hosts[m.filteredHosts[m.hostCursor]], true
}

func (m model) findKeyByName(name string) (sshkeys.KeyInfo, bool) {
	for _, k := range m.keys {
		if k.Name == name {
			return k, true
		}
	}
	return sshkeys.KeyInfo{}, false
}

func (m model) listVisibleRows() int {
	g := m.computeLayout()
	rows := g.leftInnerH - 4
	if rows < 2 {
		return 2
	}
	return rows
}

func (m *model) ensureCursorVisible() {
	vis := m.listVisibleRows()
	if m.keyCursor < m.keyOffset {
		m.keyOffset = m.keyCursor
	}
	if m.keyCursor >= m.keyOffset+vis {
		m.keyOffset = m.keyCursor - vis + 1
	}
	if m.keyOffset < 0 {
		m.keyOffset = 0
	}

	if m.hostCursor < m.hostOffset {
		m.hostOffset = m.hostCursor
	}
	if m.hostCursor >= m.hostOffset+vis {
		m.hostOffset = m.hostCursor - vis + 1
	}
	if m.hostOffset < 0 {
		m.hostOffset = 0
	}
}

func (m *model) syncDetailViewport(resetTop bool) {
	if m.width == 0 || m.height == 0 {
		return
	}
	g := m.computeLayout()
	contentW := max(20, g.rightInnerW-2)
	vpH := max(3, g.rightInnerH-2)

	m.detailVP.Width = contentW
	m.detailVP.Height = vpH
	if m.tab == tabHosts {
		m.detailVP.SetContent(m.buildHostDetailBody(contentW))
	} else {
		m.detailVP.SetContent(m.buildKeyDetailBody(contentW))
	}
	if resetTop {
		m.detailVP.GotoTop()
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureCursorVisible()
		m.syncDetailViewport(false)
		return m, nil

	case dataLoadedMsg:
		m.busy = false
		if msg.err != nil {
			return m, m.setToast(toastError, "Erreur : "+msg.err.Error())
		}
		preserveKey := msg.selectKey
		if preserveKey == "" {
			if cur, ok := m.selectedKey(); ok {
				preserveKey = cur.Name
			}
		}
		preserveHost := msg.selectHost
		if preserveHost == "" {
			if cur, ok := m.selectedHost(); ok {
				preserveHost = cur.Host
			}
		}
		m.keys = msg.keys
		m.hosts = msg.hosts
		m.configExists = msg.configExists
		m.sshDir = msg.sshDir
		m.applyFilter(preserveKey, preserveHost)
		m.syncDetailViewport(msg.selectKey != "" || msg.selectHost != "")
		return m, nil

	case keyCreatedMsg:
		m.busy = false
		if msg.err != nil {
			m.wizard.errMsg = msg.err.Error()
			return m, nil
		}
		m.filterInput.SetValue("")
		m.wizard.setCreated(msg.key)
		return m, loadDataCmd(msg.key.Name, "")

	case agentAddFinishedMsg:
		if msg.err != nil {
			return m, tea.Batch(
				loadDataCmd(msg.keyName, ""),
				m.setToast(toastError, "ssh-add : "+msg.err.Error()),
			)
		}
		return m, tea.Batch(
			loadDataCmd(msg.keyName, ""),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s chargée dans ssh-agent", msg.keyName)),
		)

	case passphraseFinishedMsg:
		if msg.err != nil {
			return m, tea.Batch(
				loadDataCmd(msg.keyName, ""),
				m.setToast(toastInfo, "Changement de passphrase annulé ou échoué"),
			)
		}
		return m, tea.Batch(
			loadDataCmd(msg.keyName, ""),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Passphrase mise à jour pour %s", msg.keyName)),
		)

	case sshSessionFinishedMsg:
		if msg.err != nil {
			return m, tea.Batch(
				loadDataCmd(msg.keyName, ""),
				m.setToast(toastInfo, fmt.Sprintf("Session SSH (%s) fermée (%v)", msg.label, msg.err)),
			)
		}
		return m, tea.Batch(
			loadDataCmd(msg.keyName, ""),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Session SSH (%s) terminée", msg.label)),
		)

	case tunnelFinishedMsg:
		if msg.err != nil {
			return m, tea.Batch(
				loadDataCmd("", ""),
				m.setToast(toastInfo, fmt.Sprintf("Tunnel fermé (%s)", msg.label)),
			)
		}
		return m, tea.Batch(
			loadDataCmd("", ""),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Tunnel fermé (%s)", msg.label)),
		)

	case deployFinishedMsg:
		if msg.err != nil {
			return m, tea.Batch(
				loadDataCmd(msg.keyName, ""),
				m.setToast(toastError, fmt.Sprintf("Déploiement vers %s échoué (%v)", msg.label, msg.err)),
			)
		}
		return m, tea.Batch(
			loadDataCmd(msg.keyName, ""),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s déployée sur %s !", msg.keyName, msg.label)),
		)

	case testConnFinishedMsg:
		if m.mode == modeTest {
			m.testConn.setResult(msg.result)
		}
		return m, nil

	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = ""
			m.toastKind = toastNone
			m.syncDetailViewport(false)
		}
		return m, nil
	}

	switch m.mode {
	case modeActions:
		return m.updateActions(msg)
	case modeHelp:
		return m.updateHelp(msg)
	case modeCreate:
		return m.updateCreate(msg)
	case modeDelete:
		return m.updateDelete(msg)
	case modeDeleteHost:
		return m.updateDeleteHost(msg)
	case modeConnect:
		return m.updateConnect(msg)
	case modeTunnel:
		return m.updateTunnel(msg)
	case modeAddHost:
		return m.updateAddHost(msg)
	case modeDeploy:
		return m.updateDeploy(msg)
	case modeTest:
		return m.updateTest(msg)
	case modeFilter:
		return m.updateFilter(msg)
	default:
		return m.updateBrowse(msg)
	}
}

func (m model) updateBrowse(msg tea.Msg) (tea.Model, tea.Cmd) {
	if mouseMsg, ok := msg.(tea.MouseMsg); ok {
		return m.handleBrowseMouse(mouseMsg)
	}

	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}

	switch keyMsg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "tab", "shift+tab":
		if m.tab == tabKeys {
			m.tab = tabHosts
		} else {
			m.tab = tabKeys
		}
		m.syncDetailViewport(true)
		return m, nil

	case "up", "k":
		if m.tab == tabKeys {
			if m.keyCursor > 0 {
				m.keyCursor--
				m.ensureCursorVisible()
				m.syncDetailViewport(true)
			}
		} else {
			if m.hostCursor > 0 {
				m.hostCursor--
				m.ensureCursorVisible()
				m.syncDetailViewport(true)
			}
		}
		return m, nil

	case "down", "j":
		if m.tab == tabKeys {
			if m.keyCursor < len(m.filteredKeys)-1 {
				m.keyCursor++
				m.ensureCursorVisible()
				m.syncDetailViewport(true)
			}
		} else {
			if m.hostCursor < len(m.filteredHosts)-1 {
				m.hostCursor++
				m.ensureCursorVisible()
				m.syncDetailViewport(true)
			}
		}
		return m, nil

	case "home":
		if m.tab == tabKeys {
			m.keyCursor = 0
		} else {
			m.hostCursor = 0
		}
		m.ensureCursorVisible()
		m.syncDetailViewport(true)
		return m, nil

	case "end":
		if m.tab == tabKeys && len(m.filteredKeys) > 0 {
			m.keyCursor = len(m.filteredKeys) - 1
		} else if m.tab == tabHosts && len(m.filteredHosts) > 0 {
			m.hostCursor = len(m.filteredHosts) - 1
		}
		m.ensureCursorVisible()
		m.syncDetailViewport(true)
		return m, nil

	case "pgdown", "ctrl+d":
		m.detailVP.LineDown(3)
		return m, nil

	case "pgup", "ctrl+u":
		m.detailVP.LineUp(3)
		return m, nil

	case "/":
		m.mode = modeFilter
		cmd := m.filterInput.Focus()
		return m, cmd

	case "esc":
		if m.filterInput.Value() != "" {
			m.filterInput.SetValue("")
			m.applyFilter("", "")
			m.syncDetailViewport(true)
		}
		return m, nil

	case "r":
		return m, tea.Batch(
			loadDataCmd("", ""),
			m.setToast(toastInfo, "Clés, hôtes et agent SSH rafraîchis"),
		)

	case "?":
		m.mode = modeHelp
		return m, nil

	case "enter", " ":
		if m.tab == tabKeys {
			k, ok := m.selectedKey()
			if !ok {
				return m, nil
			}
			m.palette = newKeyActionPalette(k)
			m.mode = modeActions
			return m, nil
		}
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		m.palette = newHostActionPalette(h)
		m.mode = modeActions
		return m, nil

	case "n":
		if m.tab == tabKeys {
			m.wizard = newCreateWizard(m.sshDir)
			m.mode = modeCreate
			return m, m.wizard.focusCurrent()
		}
		return m.executeAction(actionHostAdd)
	}

	// Raccourcis directs contextuels par onglet
	if m.tab == tabKeys {
		switch keyMsg.String() {
		case "s":
			return m.executeAction(actionSSH)
		case "f":
			return m.executeAction(actionTunnel)
		case "t":
			return m.executeAction(actionTest)
		case "u":
			return m.executeAction(actionDeploy)
		case "h":
			return m.executeAction(actionAddHost)
		case "c":
			return m.executeAction(actionCopy)
		case "g":
			return m.executeAction(actionRegenPub)
		case "a":
			return m.executeAction(actionAgent)
		case "m":
			return m.executeAction(actionChangePass)
		case "p":
			return m.executeAction(actionFixPerms)
		case "d":
			return m.executeAction(actionDelete)
		}
	} else {
		switch keyMsg.String() {
		case "s":
			return m.executeAction(actionHostSSH)
		case "f":
			return m.executeAction(actionHostTunnel)
		case "t":
			return m.executeAction(actionHostTest)
		case "g":
			return m.executeAction(actionHostJumpKey)
		case "d":
			return m.executeAction(actionHostDelete)
		}
	}

	return m, nil
}

func (m model) executeAction(act keyActionID) (tea.Model, tea.Cmd) {
	switch act {
	// --- Actions Vue Clés ---
	case actionCopy:
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		if !k.HasPub {
			return m, m.setToast(toastError, "Fichier .pub absent : utilise [g] pour le régénérer")
		}
		if err := sshkeys.CopyToClipboard(k.RawPub); err != nil {
			return m, m.setToast(toastError, err.Error())
		}
		return m, m.setToast(toastSuccess, fmt.Sprintf("✓ Clé publique %s copiée dans le presse-papiers !", k.Name))

	case actionRegenPub:
		k, ok := m.selectedKey()
		if !ok || k.HasPub || !k.HasPrivate {
			return m, nil
		}
		regen, err := sshkeys.RegeneratePubKey(k.PrivPath)
		if err != nil {
			return m, m.setToast(toastError, "Régénération impossible (passphrase requise ?) : "+err.Error())
		}
		return m, tea.Batch(
			loadDataCmd(regen.Name, ""),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Fichier %s.pub régénéré avec succès !", regen.Name)),
		)

	case actionFixPerms:
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		changed, err := sshkeys.FixPermissions(k)
		if err != nil {
			return m, m.setToast(toastError, err.Error())
		}
		if !changed {
			return m, m.setToast(toastInfo, fmt.Sprintf("Permissions de %s déjà conformes (0600 / 0644)", k.Name))
		}
		return m, tea.Batch(
			loadDataCmd(k.Name, ""),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Permissions corrigées pour %s", k.Name)),
		)

	case actionChangePass:
		k, ok := m.selectedKey()
		if !ok || !k.HasPrivate {
			return m, m.setToast(toastError, "Clé privée absente")
		}
		cmd := sshkeys.ChangePassphraseCmd(k.PrivPath)
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
			return passphraseFinishedMsg{keyName: k.Name, err: err}
		})

	case actionSSH:
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		m.connect = newConnectModal(k)
		m.mode = modeConnect
		return m, m.connect.focusCurrent()

	case actionTunnel:
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		m.tunnel = newTunnelModalForKey(k)
		m.mode = modeTunnel
		return m, m.tunnel.focusCurrent()

	case actionAddHost:
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		m.addHost = newHostModal(k, m.sshDir)
		m.mode = modeAddHost
		return m, m.addHost.focusCurrent()

	case actionDeploy:
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		if !k.HasPub {
			return m, m.setToast(toastError, "Fichier .pub absent : régénère-le d'abord avec [g]")
		}
		m.deploy = newDeployModal(k)
		m.mode = modeDeploy
		return m, m.deploy.focusCurrent()

	case actionTest:
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		m.testConn = newTestModal(k)
		m.mode = modeTest
		return m, m.testConn.focusCurrent()

	case actionAgent:
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		if k.AgentStatus == sshkeys.AgentUnavailable {
			return m, m.setToast(toastError, "Agent SSH indisponible (vérifie SSH_AUTH_SOCK)")
		}
		if k.AgentStatus == sshkeys.AgentLoaded {
			if err := sshkeys.RemoveFromAgent(k.PubPath); err != nil {
				return m, m.setToast(toastError, err.Error())
			}
			return m, tea.Batch(
				loadDataCmd(k.Name, ""),
				m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s déchargée de ssh-agent", k.Name)),
			)
		}
		if !k.HasPrivate {
			return m, m.setToast(toastError, "Clé privée absente : impossible de charger dans ssh-agent")
		}
		cmd := sshkeys.AddToAgentCmd(k.PrivPath)
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
			return agentAddFinishedMsg{keyName: k.Name, err: err}
		})

	case actionDelete:
		if _, ok := m.selectedKey(); !ok {
			return m, nil
		}
		m.deleteYes = false
		m.mode = modeDelete
		return m, nil

	// --- Actions Vue Hôtes ---
	case actionHostSSH:
		h, ok := m.selectedHost()
		if !ok || h.IsWildcard {
			return m, m.setToast(toastError, "Impossible de se connecter à un bloc wildcard (*)")
		}
		alias := h.FirstAlias()
		cmd := sshkeys.SSHConnectHostCmd(alias)
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
			return sshSessionFinishedMsg{keyName: h.PrimaryKeyName, label: alias, err: err}
		})

	case actionHostTunnel:
		h, ok := m.selectedHost()
		if !ok || h.IsWildcard {
			return m, m.setToast(toastError, "Tunnel impossible sur un bloc wildcard (*)")
		}
		m.tunnel = newTunnelModalForHost(h.FirstAlias())
		m.mode = modeTunnel
		return m, m.tunnel.focusCurrent()

	case actionHostTest:
		h, ok := m.selectedHost()
		if !ok || h.IsWildcard {
			return m, m.setToast(toastError, "Test impossible sur un bloc wildcard (*)")
		}
		tm, cmd := newTestModalForHost(h.FirstAlias())
		m.testConn = tm
		m.mode = modeTest
		return m, cmd

	case actionHostJumpKey:
		h, ok := m.selectedHost()
		if !ok || h.PrimaryKeyName == "" {
			return m, m.setToast(toastInfo, "Aucune clé locale ~/.ssh associée à cet hôte")
		}
		m.tab = tabKeys
		m.filterInput.SetValue("")
		m.applyFilter(h.PrimaryKeyName, "")
		m.syncDetailViewport(true)
		return m, nil

	case actionHostAdd:
		defaultKey := ""
		if len(m.keys) > 0 {
			defaultKey = m.keys[0].Name
		}
		m.addHost = newHostModalGeneric(defaultKey, m.sshDir)
		m.mode = modeAddHost
		return m, m.addHost.focusCurrent()

	case actionHostDelete:
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		if !h.InMainConfig {
			return m, m.setToast(toastError, "Cet hôte vient d'un fichier Include (suppression réservée à ~/.ssh/config)")
		}
		m.deleteYes = false
		m.mode = modeDeleteHost
		return m, nil
	}

	return m, nil
}

func (m model) handleBrowseMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	g := m.computeLayout()

	// Clic dans l'en-tête pour basculer entre les onglets Clés / Hôtes
	if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && msg.Y == 0 {
		// Position approximative des onglets dans l'en-tête : après "▌▌▌▌▌  GOSSH  " (~16 cols)
		if msg.X >= 15 && msg.X <= 28 && m.tab != tabKeys {
			m.tab = tabKeys
			m.syncDetailViewport(true)
			return m, nil
		}
		if msg.X > 28 && msg.X <= 44 && m.tab != tabHosts {
			m.tab = tabHosts
			m.syncDetailViewport(true)
			return m, nil
		}
	}

	inDetailPane := false
	if g.sideBySide {
		inDetailPane = msg.X >= g.detailX
	} else {
		inDetailPane = msg.Y >= g.detailY
	}

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if inDetailPane {
			m.detailVP.LineUp(3)
		} else if m.tab == tabKeys && m.keyCursor > 0 {
			m.keyCursor--
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		} else if m.tab == tabHosts && m.hostCursor > 0 {
			m.hostCursor--
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
		return m, nil

	case tea.MouseButtonWheelDown:
		if inDetailPane {
			m.detailVP.LineDown(3)
		} else if m.tab == tabKeys && m.keyCursor < len(m.filteredKeys)-1 {
			m.keyCursor++
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		} else if m.tab == tabHosts && m.hostCursor < len(m.filteredHosts)-1 {
			m.hostCursor++
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
		return m, nil

	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress || inDetailPane {
			return m, nil
		}
		row := msg.Y - g.listStartY
		if row >= 0 && row < m.listVisibleRows() {
			if m.tab == tabKeys {
				idx := m.keyOffset + row
				if idx >= 0 && idx < len(m.filteredKeys) && idx != m.keyCursor {
					m.keyCursor = idx
					m.ensureCursorVisible()
					m.syncDetailViewport(true)
				}
			} else {
				idx := m.hostOffset + row
				if idx >= 0 && idx < len(m.filteredHosts) && idx != m.hostCursor {
					m.hostCursor = idx
					m.ensureCursorVisible()
					m.syncDetailViewport(true)
				}
			}
		}
		return m, nil
	}

	return m, nil
}

func (m model) updateActions(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	cancelled, act := m.palette.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if act != actionNone {
		m.mode = modeBrowse
		return m.executeAction(act)
	}
	return m, nil
}

func (m model) updateHelp(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "esc", "?", "q", "enter":
			m.mode = modeBrowse
			return m, nil
		}
	}
	return m, nil
}

func (m model) updateFilter(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "enter":
			m.mode = modeBrowse
			m.filterInput.Blur()
			return m, nil
		case "esc":
			m.filterInput.SetValue("")
			m.filterInput.Blur()
			m.mode = modeBrowse
			m.applyFilter("", "")
			m.syncDetailViewport(true)
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.applyFilter("", "")
	m.syncDetailViewport(true)
	return m, cmd
}

func (m model) updateCreate(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	if m.busy {
		return m, nil
	}

	cmd, action := m.wizard.update(msg)
	switch action {
	case wizardCancel:
		m.mode = modeBrowse
		return m, nil
	case wizardSubmit:
		m.busy = true
		return m, createKeyCmd(m.wizard.options())
	case wizardFinish:
		m.mode = modeBrowse
		name := ""
		if m.wizard.createdKey != nil {
			name = m.wizard.createdKey.Name
		}
		return m, m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s prête !", name))
	case wizardAddHost:
		if m.wizard.createdKey != nil {
			m.addHost = newHostModal(*m.wizard.createdKey, m.sshDir)
			m.mode = modeAddHost
			return m, m.addHost.focusCurrent()
		}
		m.mode = modeBrowse
		return m, nil
	}
	return m, cmd
}

func (m model) updateAddHost(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	cmd, cancelled, entry := m.addHost.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if entry != nil {
		if err := sshconfig.AddHost(m.sshDir, *entry); err != nil {
			m.addHost.errMsg = err.Error()
			return m, nil
		}
		alias := entry.Host
		m.mode = modeBrowse
		return m, tea.Batch(
			loadDataCmd(m.addHost.keyName, alias),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Hôte %s ajouté à ~/.ssh/config", alias)),
		)
	}
	return m, cmd
}

func (m model) updateDeploy(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	cmd, cancelled, launch := m.deploy.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if launch != nil {
		m.mode = modeBrowse
		keyName := m.deploy.key.Name
		label := launch.label
		return m, tea.ExecProcess(launch.cmd, func(err error) tea.Msg {
			return deployFinishedMsg{keyName: keyName, label: label, err: err}
		})
	}
	return m, cmd
}

func (m model) updateTest(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	cmd, cancelled := m.testConn.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	return m, cmd
}

func (m model) updateConnect(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	cmd, cancelled, launch := m.connect.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if launch != nil {
		m.mode = modeBrowse
		keyName := m.connect.key.Name
		label := launch.label
		return m, tea.ExecProcess(launch.cmd, func(err error) tea.Msg {
			return sshSessionFinishedMsg{keyName: keyName, label: label, err: err}
		})
	}
	return m, cmd
}

func (m model) updateTunnel(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	cmd, cancelled, launch := m.tunnel.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if launch != nil {
		m.mode = modeBrowse
		label := launch.label
		return m, tea.ExecProcess(launch.cmd, func(err error) tea.Msg {
			return tunnelFinishedMsg{label: label, err: err}
		})
	}
	return m, cmd
}

func (m model) updateDelete(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}

	k, hasKey := m.selectedKey()
	if !hasKey {
		m.mode = modeBrowse
		return m, nil
	}

	switch keyMsg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "n":
		m.mode = modeBrowse
		return m, nil
	case "left", "right", "h", "l", "tab":
		m.deleteYes = !m.deleteYes
		return m, nil
	case "y":
		return m.performDeleteKey(k)
	case "enter":
		if !m.deleteYes {
			m.mode = modeBrowse
			return m, nil
		}
		return m.performDeleteKey(k)
	}
	return m, nil
}

func (m model) performDeleteKey(k sshkeys.KeyInfo) (tea.Model, tea.Cmd) {
	m.mode = modeBrowse
	if err := sshkeys.Delete(k); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	return m, tea.Batch(
		loadDataCmd("", ""),
		m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s supprimée", k.Name)),
	)
}

func (m model) updateDeleteHost(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}

	h, hasHost := m.selectedHost()
	if !hasHost {
		m.mode = modeBrowse
		return m, nil
	}

	switch keyMsg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "n":
		m.mode = modeBrowse
		return m, nil
	case "left", "right", "h", "l", "tab":
		m.deleteYes = !m.deleteYes
		return m, nil
	case "y":
		return m.performDeleteHost(h)
	case "enter":
		if !m.deleteYes {
			m.mode = modeBrowse
			return m, nil
		}
		return m.performDeleteHost(h)
	}
	return m, nil
}

func (m model) performDeleteHost(h sshconfig.HostEntry) (tea.Model, tea.Cmd) {
	m.mode = modeBrowse
	if err := sshconfig.DeleteHost(m.sshDir, h.Host); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	return m, tea.Batch(
		loadDataCmd("", ""),
		m.setToast(toastSuccess, fmt.Sprintf("✓ Hôte %s supprimé de ~/.ssh/config", h.Host)),
	)
}

func (m model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Chargement..."
	}

	switch m.mode {
	case modeActions:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.palette.view(m.width))
	case modeHelp:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, renderHelpModal(m.width))
	case modeCreate:
		modal := m.wizard.view(m.width)
		if m.busy {
			modal = modalStyle.Render(sectionTitleStyle.Render("Génération de la clé avec ssh-keygen..."))
		}
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
	case modeConnect:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.connect.view(m.width))
	case modeTunnel:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.tunnel.view(m.width))
	case modeAddHost:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.addHost.view(m.width))
	case modeDeploy:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.deploy.view(m.width))
	case modeTest:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.testConn.view(m.width))
	case modeDelete:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.renderDeleteKeyModal())
	case modeDeleteHost:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.renderDeleteHostModal())
	}

	header := m.renderHeader()
	footer := m.renderFooter()
	g := m.computeLayout()

	var leftPane, rightPane string
	if m.tab == tabHosts {
		leftPane = m.renderHostListPane(g.leftInnerW, g.leftInnerH)
		rightPane = m.renderHostDetailPane(g.rightInnerW, g.rightInnerH)
	} else {
		leftPane = m.renderKeyListPane(g.leftInnerW, g.leftInnerH)
		rightPane = m.renderKeyDetailPane(g.rightInnerW, g.rightInnerH)
	}

	var body string
	if g.sideBySide {
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	} else {
		body = lipgloss.JoinVertical(lipgloss.Left, leftPane, rightPane)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m model) renderHeader() string {
	loadedCount := 0
	for _, k := range m.keys {
		if k.AgentStatus == sshkeys.AgentLoaded {
			loadedCount++
		}
	}

	keysLabel := fmt.Sprintf("Clés (%d)", len(m.keys))
	hostsLabel := fmt.Sprintf("Hôtes (%d)", len(m.hosts))

	var keysTab, hostsTab string
	if m.tab == tabKeys {
		keysTab = activeTabStyle.Render(keysLabel)
		hostsTab = inactiveTabStyle.Render(hostsLabel)
	} else {
		keysTab = inactiveTabStyle.Render(keysLabel)
		hostsTab = activeTabStyle.Render(hostsLabel)
	}

	line := renderMistralBrand() + "  " + keysTab + " " + hostsTab + "   " + headerMetaStyle.Render(m.sshDir)
	if loadedCount > 0 {
		line += headerMetaStyle.Render(" · ") + headerBadgeGreen.Render(fmt.Sprintf("● %d agent", loadedCount))
	}
	return line
}

func (m model) renderKeyListPane(innerW, innerH int) string {
	contentW := max(10, innerW-2)
	var b strings.Builder

	title := sectionTitleStyle.Render("Clés SSH")
	if m.filterInput.Value() != "" {
		title += mutedStyle.Render(fmt.Sprintf(" (%d/%d)", len(m.filteredKeys), len(m.keys)))
	}
	b.WriteString(title + "\n")

	if m.mode == modeFilter || m.filterInput.Value() != "" {
		m.filterInput.Width = max(8, contentW-4)
		b.WriteString(m.filterInput.View() + "\n")
	} else {
		b.WriteString(mutedStyle.Render("/ pour filtrer...") + "\n")
	}
	b.WriteString(mutedStyle.Render(strings.Repeat("─", contentW)) + "\n")

	if len(m.keys) == 0 {
		b.WriteString("\n" + mutedStyle.Render("Aucune clé dans ~/.ssh") + "\n")
		b.WriteString(helpPair("n", "créer une clé"))
	} else if len(m.filteredKeys) == 0 {
		b.WriteString("\n" + mutedStyle.Render("Aucun résultat"))
	} else {
		maxRows := max(1, innerH-4)
		end := min(len(m.filteredKeys), m.keyOffset+maxRows)

		for idx := m.keyOffset; idx < end; idx++ {
			k := m.keys[m.filteredKeys[idx]]
			selected := idx == m.keyCursor

			cursor := "  "
			if selected {
				cursor = "▸ "
			}

			agentDot := " "
			if k.AgentStatus == sshkeys.AgentLoaded {
				agentDot = successStyle.Render("●")
			}

			warnIcon := ""
			warnLen := 0
			switch k.Audit.Level {
			case sshkeys.HealthRisk:
				warnIcon = " " + dangerStyle.Render("✗")
				warnLen = 2
			case sshkeys.HealthWarn:
				warnIcon = " " + warningStyle.Render("!")
				warnLen = 2
			}

			typeTag := k.ShortType
			availName := contentW - 5 - utf8.RuneCountInString(typeTag) - warnLen
			if availName < 6 {
				availName = 6
			}
			displayName := truncate(k.Name, availName)
			padSpaces := max(1, contentW-4-utf8.RuneCountInString(displayName)-utf8.RuneCountInString(typeTag)-warnLen)

			if selected {
				rowText := cursor + displayName + strings.Repeat(" ", padSpaces) + typeTag
				b.WriteString(agentDot + " " + selectedItemStyle.Render(rowText) + warnIcon)
			} else {
				b.WriteString(agentDot + " " + normalItemStyle.Render(cursor+displayName) +
					strings.Repeat(" ", padSpaces) + keyTypeBadgeStyle.Render(typeTag) + warnIcon)
			}
			if idx < end-1 {
				b.WriteString("\n")
			}
		}

		if len(m.filteredKeys) > maxRows {
			b.WriteString("\n" + mutedStyle.Render(fmt.Sprintf("  %d/%d", m.keyCursor+1, len(m.filteredKeys))))
		}
	}

	style := activePaneStyle
	if m.mode == modeFilter {
		style = activePaneStyle.BorderForeground(colorYellow)
	}
	return style.Width(innerW).Height(innerH).Render(b.String())
}

func (m model) renderHostListPane(innerW, innerH int) string {
	contentW := max(10, innerW-2)
	var b strings.Builder

	title := sectionTitleStyle.Render("Hôtes ~/.ssh/config")
	if m.filterInput.Value() != "" {
		title += mutedStyle.Render(fmt.Sprintf(" (%d/%d)", len(m.filteredHosts), len(m.hosts)))
	}
	b.WriteString(title + "\n")

	if m.mode == modeFilter || m.filterInput.Value() != "" {
		m.filterInput.Width = max(8, contentW-4)
		b.WriteString(m.filterInput.View() + "\n")
	} else {
		b.WriteString(mutedStyle.Render("/ pour filtrer...") + "\n")
	}
	b.WriteString(mutedStyle.Render(strings.Repeat("─", contentW)) + "\n")

	if len(m.hosts) == 0 {
		b.WriteString("\n" + mutedStyle.Render("Aucun hôte dans ~/.ssh/config") + "\n")
		b.WriteString(helpPair("n", "ajouter un hôte"))
	} else if len(m.filteredHosts) == 0 {
		b.WriteString("\n" + mutedStyle.Render("Aucun résultat"))
	} else {
		maxRows := max(1, innerH-4)
		end := min(len(m.filteredHosts), m.hostOffset+maxRows)

		for idx := m.hostOffset; idx < end; idx++ {
			h := m.hosts[m.filteredHosts[idx]]
			selected := idx == m.hostCursor

			cursor := "  "
			if selected {
				cursor = "▸ "
			}

			tag := h.HostName
			if tag == "" {
				tag = "-"
			}
			tag = truncate(tag, max(8, contentW/2))

			availHost := contentW - 3 - utf8.RuneCountInString(tag)
			if availHost < 6 {
				availHost = 6
			}
			displayHost := truncate(h.Host, availHost)
			padSpaces := max(1, contentW-2-utf8.RuneCountInString(displayHost)-utf8.RuneCountInString(tag))

			if selected {
				rowText := cursor + displayHost + strings.Repeat(" ", padSpaces) + tag
				b.WriteString(selectedItemStyle.Render(rowText))
			} else {
				hostStyled := normalItemStyle.Render(cursor + displayHost)
				if h.IsWildcard {
					hostStyled = mutedStyle.Render(cursor + displayHost)
				}
				b.WriteString(hostStyled + strings.Repeat(" ", padSpaces) + mutedStyle.Render(tag))
			}
			if idx < end-1 {
				b.WriteString("\n")
			}
		}

		if len(m.filteredHosts) > maxRows {
			b.WriteString("\n" + mutedStyle.Render(fmt.Sprintf("  %d/%d", m.hostCursor+1, len(m.filteredHosts))))
		}
	}

	style := activePaneStyle
	if m.mode == modeFilter {
		style = activePaneStyle.BorderForeground(colorYellow)
	}
	return style.Width(innerW).Height(innerH).Render(b.String())
}

func (m model) renderKeyDetailPane(innerW, innerH int) string {
	contentW := max(20, innerW-2)
	k, ok := m.selectedKey()
	if !ok {
		empty := sectionTitleStyle.Render("Détails") + "\n\n" +
			mutedStyle.Render("Sélectionne une clé ou appuie sur ") +
			helpKeyStyle.Render("n") +
			mutedStyle.Render(" pour en créer une nouvelle.")
		return paneStyle.Width(innerW).Height(innerH).Render(empty)
	}

	scrollBadge := ""
	if m.detailVP.TotalLineCount() > m.detailVP.Height {
		pct := int(m.detailVP.ScrollPercent() * 100)
		scrollBadge = mutedStyle.Render(fmt.Sprintf("↕ %d%%", pct))
	}

	healthBadge := renderHealthBadge(k.Audit.Level)
	pathDisplay := k.PubPath
	if !k.HasPub {
		pathDisplay = k.PrivPath
	}

	titleLeft := hostNameStyle.Render(k.Name) + "  " + healthBadge + "  " +
		mutedStyle.Render(truncate(pathDisplay, max(10, contentW-utf8.RuneCountInString(k.Name)-26)))
	headerLine := titleLeft
	if scrollBadge != "" {
		gap := max(1, contentW-lipgloss.Width(titleLeft)-lipgloss.Width(scrollBadge))
		headerLine = titleLeft + strings.Repeat(" ", gap) + scrollBadge
	}

	var b strings.Builder
	b.WriteString(headerLine + "\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("─", contentW)) + "\n")
	b.WriteString(m.detailVP.View())

	return paneStyle.Width(innerW).Height(innerH).Render(b.String())
}

func renderHealthBadge(lvl sshkeys.HealthLevel) string {
	switch lvl {
	case sshkeys.HealthGood:
		return successStyle.Render("✓ Saine")
	case sshkeys.HealthWarn:
		return warningStyle.Render("! À renforcer")
	default:
		return dangerStyle.Render("✗ Risque")
	}
}

func (m model) buildKeyDetailBody(contentW int) string {
	k, ok := m.selectedKey()
	if !ok {
		return ""
	}

	var b strings.Builder
	maxValW := max(12, contentW-14)

	typeStr := k.Type
	if k.KeyBits > 0 {
		typeStr = fmt.Sprintf("%s (%d bits)", k.Type, k.KeyBits)
	}

	commentVal := truncate(k.Comment, maxValW)
	if commentVal == "" {
		commentVal = mutedStyle.Render("(aucun)")
	}

	pubPermStr := mutedStyle.Render("(absent · g pour régénérer)")
	if k.HasPub {
		pubPermStr = mutedStyle.Render(fmt.Sprintf("%04o", k.PubPerm))
		if k.PubPerm != 0o644 {
			pubPermStr = warningStyle.Render(fmt.Sprintf("%04o (recommandé : 0644 · p pour corriger)", k.PubPerm))
		}
	}

	privVal := dangerStyle.Render("✗ absente")
	if k.HasPrivate {
		if k.PrivPerm != 0o600 {
			privVal = warningStyle.Render(fmt.Sprintf("! présente (%04o · p pour corriger -> 0600)", k.PrivPerm))
		} else {
			privVal = successStyle.Render(fmt.Sprintf("✓ présente (%04o)", k.PrivPerm))
		}
	}

	passVal := mutedStyle.Render("-")
	if k.HasPrivate {
		switch k.Passphrase {
		case sshkeys.PassphraseProtected:
			passVal = successStyle.Render("✓ protégée")
		case sshkeys.PassphraseNone:
			passVal = warningStyle.Render("! aucune passphrase  (m pour définir)")
		default:
			passVal = mutedStyle.Render("inconnue")
		}
	}

	agentVal := mutedStyle.Render("indisponible")
	switch k.AgentStatus {
	case sshkeys.AgentLoaded:
		agentVal = successStyle.Render("✓ chargée dans ssh-agent")
	case sshkeys.AgentNotLoaded:
		agentVal = mutedStyle.Render("✗ non chargée  (a pour charger)")
	}

	b.WriteString(labelStyle.Render("Type") + keyTypeBadgeStyle.Render(typeStr) + "\n")
	b.WriteString(labelStyle.Render("Commentaire") + commentVal + "\n")
	b.WriteString(labelStyle.Render("Empreinte") + fingerprintStyle.Render(truncate(k.Fingerprint, maxValW)) + "\n")
	b.WriteString(labelStyle.Render("Clé privée") + privVal + "\n")
	b.WriteString(labelStyle.Render("Passphrase") + passVal + "\n")
	b.WriteString(labelStyle.Render("Permissions") + pubPermStr + "\n")
	b.WriteString(labelStyle.Render("Agent SSH") + agentVal + "\n")
	b.WriteString(labelStyle.Render("Modifiée le") + mutedStyle.Render(k.ModTime.Format("2006-01-02 15:04:05")) + "\n")

	// Section Audit sécurité (affichée si alertes détectées)
	if len(k.Audit.Issues) > 0 {
		b.WriteString("\n" + sectionTitleStyle.Render("Audit sécurité") + "\n")
		for _, iss := range k.Audit.Issues {
			if iss.Level == sshkeys.HealthRisk {
				b.WriteString("  " + dangerStyle.Render("✗ "+iss.Message) + "\n")
			} else {
				b.WriteString("  " + warningStyle.Render("! "+iss.Message) + "\n")
			}
		}
	}

	// Section ~/.ssh/config
	b.WriteString("\n" + sectionTitleStyle.Render("Utilisée dans ~/.ssh/config"))
	if !k.ConfigExists {
		b.WriteString(" " + mutedStyle.Render("(fichier absent · h pour ajouter)") + "\n")
	} else if len(k.ConfigUsages) == 0 {
		b.WriteString(" " + mutedStyle.Render("(aucun hôte · h pour ajouter)") + "\n")
	} else {
		b.WriteString(mutedStyle.Render(fmt.Sprintf(" (%d)", len(k.ConfigUsages))) + "\n")
		mainConfig := filepath.Join(m.sshDir, "config")
		for _, u := range k.ConfigUsages {
			target := formatTarget(u.User, u.HostName, u.Port)
			src := ""
			if u.Source != mainConfig {
				if rel, err := filepath.Rel(m.sshDir, u.Source); err == nil && !strings.HasPrefix(rel, "..") {
					src = mutedStyle.Render("  [" + rel + "]")
				}
			}
			line := "  " + hostNameStyle.Render(u.Host) + mutedStyle.Render(" → ") + keyTypeBadgeStyle.Render(target) + src
			b.WriteString(line + "\n")
		}
	}

	// Clé publique complète (si présente)
	if k.HasPub {
		b.WriteString("\n" + sectionTitleStyle.Render("Clé publique") + " " + mutedStyle.Render("(c pour copier)") + "\n")
		wrapW := max(20, contentW-4)
		wrapped := wrapAllText(k.RawPub, wrapW)
		b.WriteString(pubKeyBoxStyle.Width(contentW - 2).Render(wrapped))
	}

	return b.String()
}

func (m model) renderHostDetailPane(innerW, innerH int) string {
	contentW := max(20, innerW-2)
	h, ok := m.selectedHost()
	if !ok {
		empty := sectionTitleStyle.Render("Détails de l'hôte") + "\n\n" +
			mutedStyle.Render("Aucun hôte dans ~/.ssh/config. Appuie sur ") +
			helpKeyStyle.Render("n") +
			mutedStyle.Render(" pour en ajouter un.")
		return paneStyle.Width(innerW).Height(innerH).Render(empty)
	}

	scrollBadge := ""
	if m.detailVP.TotalLineCount() > m.detailVP.Height {
		pct := int(m.detailVP.ScrollPercent() * 100)
		scrollBadge = mutedStyle.Render(fmt.Sprintf("↕ %d%%", pct))
	}

	relSrc := h.Source
	if rel, err := filepath.Rel(m.sshDir, h.Source); err == nil && !strings.HasPrefix(rel, "..") {
		relSrc = "~/.ssh/" + rel
	}

	titleLeft := hostNameStyle.Render(h.Host) + "  " + mutedStyle.Render(relSrc)
	headerLine := titleLeft
	if scrollBadge != "" {
		gap := max(1, contentW-lipgloss.Width(titleLeft)-lipgloss.Width(scrollBadge))
		headerLine = titleLeft + strings.Repeat(" ", gap) + scrollBadge
	}

	var b strings.Builder
	b.WriteString(headerLine + "\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("─", contentW)) + "\n")
	b.WriteString(m.detailVP.View())

	return paneStyle.Width(innerW).Height(innerH).Render(b.String())
}

func (m model) buildHostDetailBody(contentW int) string {
	h, ok := m.selectedHost()
	if !ok {
		return ""
	}

	var b strings.Builder

	hostName := h.HostName
	if hostName == "" {
		hostName = mutedStyle.Render("(non défini)")
	} else {
		hostName = keyTypeBadgeStyle.Render(hostName)
	}
	userVal := h.User
	if userVal == "" {
		userVal = mutedStyle.Render("(utilisateur courant)")
	}
	portVal := h.Port
	if portVal == "" {
		portVal = mutedStyle.Render("22 (défaut)")
	}

	b.WriteString(labelStyle.Render("HostName") + hostName + "\n")
	b.WriteString(labelStyle.Render("User") + userVal + "\n")
	b.WriteString(labelStyle.Render("Port") + portVal + "\n")

	if h.ProxyJump != "" {
		b.WriteString(labelStyle.Render("ProxyJump") + normalItemStyle.Render(h.ProxyJump) + "\n")
	}
	if h.ForwardAgent != "" {
		b.WriteString(labelStyle.Render("ForwardAgent") + normalItemStyle.Render(h.ForwardAgent) + "\n")
	}
	if h.IdentitiesOnly != "" {
		b.WriteString(labelStyle.Render("IdentitiesOnly") + mutedStyle.Render(h.IdentitiesOnly) + "\n")
	}

	// Clé(s) associée(s)
	b.WriteString("\n" + sectionTitleStyle.Render("Clé SSH associée") + "\n")
	if len(h.IdentityFiles) == 0 {
		b.WriteString("  " + mutedStyle.Render("Aucune IdentityFile explicite (utilise l'agent ou les clés par défaut)") + "\n")
	} else {
		for _, idFile := range h.IdentityFiles {
			b.WriteString("  " + fingerprintStyle.Render(idFile))
			if h.PrimaryKeyName != "" {
				if k, found := m.findKeyByName(h.PrimaryKeyName); found {
					badge := renderHealthBadge(k.Audit.Level)
					agentStr := ""
					if k.AgentStatus == sshkeys.AgentLoaded {
						agentStr = " · " + successStyle.Render("● agent")
					}
					b.WriteString("  " + badge + agentStr)
				}
			}
			b.WriteString("\n")
		}
		if h.PrimaryKeyName != "" {
			b.WriteString("  " + mutedStyle.Render("Astuce : appuie sur [g] pour inspecter la clé "+h.PrimaryKeyName) + "\n")
		}
	}

	if !h.IsWildcard {
		alias := h.FirstAlias()
		b.WriteString("\n" + sectionTitleStyle.Render("Commandes rapides") + "\n")
		b.WriteString("  " + shortcutBadgeStyle.Render("[s]") + " " + mutedStyle.Render("ssh "+alias) + "\n")
		b.WriteString("  " + shortcutBadgeStyle.Render("[f]") + " " + mutedStyle.Render("ssh -N -L <local>:localhost:<distant> "+alias) + "\n")
		b.WriteString("  " + shortcutBadgeStyle.Render("[t]") + " " + mutedStyle.Render("Tester l'authentification SSH") + "\n")
	} else {
		b.WriteString("\n" + mutedStyle.Render("Bloc générique (wildcard) appliqué à plusieurs hôtes.") + "\n")
	}

	return b.String()
}

func (m model) renderDeleteKeyModal() string {
	k, ok := m.selectedKey()
	if !ok {
		return ""
	}

	var b strings.Builder
	b.WriteString(dangerStyle.Render("Supprimer la clé SSH ?") + "\n\n")
	b.WriteString("Tu es sur le point de supprimer définitivement :\n")
	if k.HasPub {
		b.WriteString("  • " + hostNameStyle.Render(k.PubPath) + "\n")
	}
	if k.HasPrivate {
		b.WriteString("  • " + dangerStyle.Render(k.PrivPath) + " " + mutedStyle.Render("(clé privée)") + "\n")
	}
	if len(k.ConfigUsages) > 0 {
		b.WriteString("\n" + warningStyle.Render(fmt.Sprintf("! Attention : référencée par %d hôte(s) dans ~/.ssh/config", len(k.ConfigUsages))) + "\n")
	}
	b.WriteString("\n")

	cancelBtn := activeButtonStyle.Render("Annuler")
	deleteBtn := inactiveButtonStyle.Render("Supprimer")
	if m.deleteYes {
		cancelBtn = inactiveButtonStyle.Render("Annuler")
		deleteBtn = dangerButtonStyle.Render("Supprimer")
	}
	b.WriteString(cancelBtn + "   " + deleteBtn + "\n\n")
	b.WriteString(helpPair("←/→", "choisir") + "  " + helpPair("Entrée", "valider") + "  " + helpPair("Esc", "annuler"))

	return dangerModalStyle.Padding(1, 3).Width(min(64, max(46, m.width-6))).Render(b.String())
}

func (m model) renderDeleteHostModal() string {
	h, ok := m.selectedHost()
	if !ok {
		return ""
	}

	var b strings.Builder
	b.WriteString(dangerStyle.Render("Supprimer cet hôte de ~/.ssh/config ?") + "\n\n")
	b.WriteString("Le bloc suivant sera retiré de ~/.ssh/config :\n")
	b.WriteString("  • " + hostNameStyle.Render("Host "+h.Host))
	if h.HostName != "" {
		b.WriteString(mutedStyle.Render(" → ") + keyTypeBadgeStyle.Render(formatTarget(h.User, h.HostName, h.Port)))
	}
	b.WriteString("\n" + mutedStyle.Render("(Tes fichiers de clés SSH ne seront pas supprimés.)") + "\n\n")

	cancelBtn := activeButtonStyle.Render("Annuler")
	deleteBtn := inactiveButtonStyle.Render("Supprimer")
	if m.deleteYes {
		cancelBtn = inactiveButtonStyle.Render("Annuler")
		deleteBtn = dangerButtonStyle.Render("Supprimer")
	}
	b.WriteString(cancelBtn + "   " + deleteBtn + "\n\n")
	b.WriteString(helpPair("←/→", "choisir") + "  " + helpPair("Entrée", "valider") + "  " + helpPair("Esc", "annuler"))

	return dangerModalStyle.Padding(1, 3).Width(min(64, max(46, m.width-6))).Render(b.String())
}

func (m model) renderFooter() string {
	var toastLine string
	switch m.toastKind {
	case toastSuccess:
		toastLine = toastSuccessStyle.Render(m.toast)
	case toastError:
		toastLine = toastErrorStyle.Render("✗ " + m.toast)
	case toastInfo:
		toastLine = toastInfoStyle.Render(m.toast)
	}

	var help string
	if m.mode == modeFilter {
		help = strings.Join([]string{
			helpPair("Entrée", "valider filtre"),
			helpPair("Esc", "effacer"),
		}, "   ")
	} else if m.tab == tabHosts {
		help = strings.Join([]string{
			helpPair("Tab", "clés"),
			helpPair("↑/↓", "nav"),
			helpPair("Entrée", "actions"),
			helpPair("n", "+hôte"),
			helpPair("/", "filtrer"),
			helpPair("?", "aide"),
			helpPair("q", "quitter"),
		}, "   ")
	} else {
		parts := []string{
			helpPair("Tab", "hôtes"),
			helpPair("↑/↓", "nav"),
			helpPair("Entrée", "actions"),
			helpPair("n", "créer"),
			helpPair("/", "filtrer"),
		}
		if k, ok := m.selectedKey(); ok && k.NeedsPermFix() {
			parts = append(parts, warningStyle.Render("[p] fix perms"))
		}
		parts = append(parts,
			helpPair("?", "aide"),
			helpPair("q", "quitter"),
		)
		help = strings.Join(parts, "   ")
	}

	if toastLine != "" {
		return toastLine + "\n" + help
	}
	return help
}

func helpPair(key, desc string) string {
	return helpKeyStyle.Render("["+key+"]") + " " + helpDescStyle.Render(desc)
}

func formatTarget(user, hostName, port string) string {
	target := hostName
	if target == "" {
		target = "-"
	}
	if user != "" {
		target = user + "@" + target
	}
	if port != "" && port != "22" {
		target += ":" + port
	}
	return target
}

func truncate(s string, maxLen int) string {
	if maxLen <= 1 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}

func wrapAllText(s string, width int) string {
	if width <= 0 {
		return s
	}
	runes := []rune(s)
	var lines []string
	for len(runes) > 0 {
		n := min(width, len(runes))
		lines = append(lines, string(runes[:n]))
		runes = runes[n:]
	}
	return strings.Join(lines, "\n")
}
