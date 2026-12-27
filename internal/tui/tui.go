package tui

import (
	"fmt"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

type activeTab int

const (
	tabKeys activeTab = iota
	tabHosts
)

type uiMode int

const (
	modeBrowse uiMode = iota
	modeSplash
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
	splash        splashState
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

// Run lance l'interface interactive plein écran Bubble Tea avec écran splash ChaosGateKeeper et support souris.
func Run() error {
	p := tea.NewProgram(initialModelWithSplash(), tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := p.Run()
	return err
}

func initialModelWithSplash() model {
	m := initialModel()
	m.mode = modeSplash
	return m
}

func initialModel() model {
	fi := textinput.New()
	fi.Placeholder = "filtrer..."
	fi.Prompt = "/ "
	fi.CharLimit = 64

	return model{
		tab:         tabKeys,
		mode:        modeBrowse,
		filterInput: fi,
		detailVP:    viewport.New(40, 20),
	}
}

func (m model) Init() tea.Cmd {
	if m.mode == modeSplash {
		return tea.Batch(loadDataCmd("", ""), splashTickCmd())
	}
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

	bodyH := max(8, m.height-headerH-footerH-2)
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
	return max(2, m.computeLayout().leftInnerH-4)
}

func (m *model) ensureCursorVisible() {
	vis := m.listVisibleRows()
	m.keyOffset = clampOffset(m.keyCursor, m.keyOffset, vis)
	m.hostOffset = clampOffset(m.hostCursor, m.hostOffset, vis)
}

func clampOffset(cursor, offset, visible int) int {
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+visible {
		offset = cursor - visible + 1
	}
	return max(0, offset)
}

func (m *model) syncDetailViewport(resetTop bool) {
	if m.width == 0 || m.height == 0 {
		return
	}
	g := m.computeLayout()
	contentW := max(20, g.rightInnerW-2)
	m.detailVP.Width = contentW
	m.detailVP.Height = max(3, g.rightInnerH-2)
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

	case splashTickMsg:
		if m.mode != modeSplash {
			return m, nil
		}
		if m.splash.advance() {
			m.mode = modeBrowse
			m.syncDetailViewport(true)
			return m, nil
		}
		return m, splashTickCmd()

	case dataLoadedMsg:
		return m.handleDataLoaded(msg)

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
		return m.finishExternal(msg.keyName, msg.err,
			fmt.Sprintf("✓ Clé %s chargée dans ssh-agent", msg.keyName),
			toastError, "ssh-add : ")

	case passphraseFinishedMsg:
		return m.finishExternal(msg.keyName, msg.err,
			fmt.Sprintf("✓ Passphrase mise à jour pour %s", msg.keyName),
			toastInfo, "Changement de passphrase annulé ou échoué : ")

	case sshSessionFinishedMsg:
		return m.finishExternal(msg.keyName, msg.err,
			fmt.Sprintf("✓ Session SSH (%s) terminée", msg.label),
			toastInfo, fmt.Sprintf("Session SSH (%s) fermée : ", msg.label))

	case tunnelFinishedMsg:
		return m.finishExternal("", msg.err,
			fmt.Sprintf("✓ Tunnel fermé (%s)", msg.label),
			toastInfo, fmt.Sprintf("Tunnel fermé (%s) : ", msg.label))

	case deployFinishedMsg:
		return m.finishExternal(msg.keyName, msg.err,
			fmt.Sprintf("✓ Clé %s déployée sur %s !", msg.keyName, msg.label),
			toastError, fmt.Sprintf("Déploiement vers %s échoué : ", msg.label))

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

	return m.routeByMode(msg)
}

func (m model) handleDataLoaded(msg dataLoadedMsg) (tea.Model, tea.Cmd) {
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
}

func (m model) finishExternal(selectKey string, err error, okMsg string, errKind toastKind, errPrefix string) (tea.Model, tea.Cmd) {
	if err != nil {
		return m, tea.Batch(
			loadDataCmd(selectKey, ""),
			m.setToast(errKind, errPrefix+err.Error()),
		)
	}
	return m, tea.Batch(
		loadDataCmd(selectKey, ""),
		m.setToast(toastSuccess, okMsg),
	)
}
