package tui

import (
	"fmt"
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

type uiMode int

const (
	modeBrowse uiMode = iota
	modeFilter
	modeCreate
	modeDelete
	modeConnect
)

type toastKind int

const (
	toastNone toastKind = iota
	toastSuccess
	toastError
	toastInfo
)

type keysLoadedMsg struct {
	keys       []sshkeys.KeyInfo
	sshDir     string
	selectName string
	err        error
}

type keyCreatedMsg struct {
	key *sshkeys.KeyInfo
	err error
}

type agentAddFinishedMsg struct {
	keyName string
	err     error
}

type sshSessionFinishedMsg struct {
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
	listStartY  int // ligne Y absolue du premier élément de la liste
	detailX     int // colonne X absolue du début du panneau détail
	detailY     int // ligne Y absolue du début du panneau détail
}

type model struct {
	mode        uiMode
	width       int
	height      int
	sshDir      string
	keys        []sshkeys.KeyInfo
	filtered    []int // indices dans keys
	cursor      int
	listOffset  int
	filterInput textinput.Model
	detailVP    viewport.Model
	wizard      createWizard
	connect     connectModal
	deleteYes   bool
	toast       string
	toastKind   toastKind
	toastID     int
	busy        bool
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
	fi.Placeholder = "filtrer par nom, type, commentaire, host..."
	fi.Prompt = "/ "
	fi.CharLimit = 64

	vp := viewport.New(40, 20)

	return model{
		mode:        modeBrowse,
		filterInput: fi,
		detailVP:    vp,
	}
}

func (m model) Init() tea.Cmd {
	return loadKeysCmd("")
}

func loadKeysCmd(selectName string) tea.Cmd {
	return func() tea.Msg {
		keys, sshDir, err := sshkeys.ListAll()
		return keysLoadedMsg{
			keys:       keys,
			sshDir:     sshDir,
			selectName: selectName,
			err:        err,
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
		leftOuterW := max(28, min(38, m.width*34/100))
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
			// header(1) + top border(1) + titre(1) + filtre(1) + séparateur(1) = 5
			listStartY: headerH + 4,
			detailX:    leftOuterW + 1,
			detailY:    headerH,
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

func (m *model) applyFilter(preserveName string) {
	q := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	m.filtered = m.filtered[:0]

	for i, k := range m.keys {
		if q == "" || matchesKey(k, q) {
			m.filtered = append(m.filtered, i)
		}
	}

	if preserveName != "" {
		for idx, ki := range m.filtered {
			if m.keys[ki].Name == preserveName {
				m.cursor = idx
				m.ensureCursorVisible()
				return
			}
		}
	}

	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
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

func (m model) selectedKey() (sshkeys.KeyInfo, bool) {
	if len(m.filtered) == 0 || m.cursor < 0 || m.cursor >= len(m.filtered) {
		return sshkeys.KeyInfo{}, false
	}
	return m.keys[m.filtered[m.cursor]], true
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
	if m.cursor < m.listOffset {
		m.listOffset = m.cursor
	}
	if m.cursor >= m.listOffset+vis {
		m.listOffset = m.cursor - vis + 1
	}
	if m.listOffset < 0 {
		m.listOffset = 0
	}
}

func (m *model) syncDetailViewport(resetTop bool) {
	if m.width == 0 || m.height == 0 {
		return
	}
	g := m.computeLayout()
	contentW := max(20, g.rightInnerW-2)
	// Réserve 2 lignes pour l'en-tête fixe du panneau détail (titre + séparateur)
	vpH := max(3, g.rightInnerH-2)

	m.detailVP.Width = contentW
	m.detailVP.Height = vpH
	m.detailVP.SetContent(m.buildDetailBody(contentW))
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

	case keysLoadedMsg:
		m.busy = false
		if msg.err != nil {
			return m, m.setToast(toastError, "Erreur : "+msg.err.Error())
		}
		preserve := msg.selectName
		if preserve == "" {
			if cur, ok := m.selectedKey(); ok {
				preserve = cur.Name
			}
		}
		m.keys = msg.keys
		m.sshDir = msg.sshDir
		m.applyFilter(preserve)
		m.syncDetailViewport(msg.selectName != "")
		return m, nil

	case keyCreatedMsg:
		m.busy = false
		if msg.err != nil {
			m.wizard.errMsg = msg.err.Error()
			return m, nil
		}
		m.mode = modeBrowse
		m.filterInput.SetValue("")
		return m, tea.Batch(
			loadKeysCmd(msg.key.Name),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s créée avec succès !", msg.key.Name)),
		)

	case agentAddFinishedMsg:
		if msg.err != nil {
			return m, tea.Batch(
				loadKeysCmd(msg.keyName),
				m.setToast(toastError, "ssh-add : "+msg.err.Error()),
			)
		}
		return m, tea.Batch(
			loadKeysCmd(msg.keyName),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s chargée dans ssh-agent", msg.keyName)),
		)

	case sshSessionFinishedMsg:
		if msg.err != nil {
			return m, tea.Batch(
				loadKeysCmd(msg.keyName),
				m.setToast(toastInfo, fmt.Sprintf("Session SSH (%s) fermée (%v)", msg.label, msg.err)),
			)
		}
		return m, tea.Batch(
			loadKeysCmd(msg.keyName),
			m.setToast(toastSuccess, fmt.Sprintf("✓ Session SSH (%s) terminée", msg.label)),
		)

	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = ""
			m.toastKind = toastNone
			m.syncDetailViewport(false)
		}
		return m, nil
	}

	switch m.mode {
	case modeCreate:
		return m.updateCreate(msg)
	case modeDelete:
		return m.updateDelete(msg)
	case modeConnect:
		return m.updateConnect(msg)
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

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
		return m, nil

	case "down", "j":
		if m.cursor < len(m.filtered)-1 {
			m.cursor++
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
		return m, nil

	case "g", "home":
		m.cursor = 0
		m.ensureCursorVisible()
		m.syncDetailViewport(true)
		return m, nil

	case "G", "end":
		if len(m.filtered) > 0 {
			m.cursor = len(m.filtered) - 1
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
		return m, nil

	// Scroll du panneau de détails
	case "J", "pgdown", "ctrl+d":
		m.detailVP.LineDown(3)
		return m, nil

	case "K", "pgup", "ctrl+u":
		m.detailVP.LineUp(3)
		return m, nil

	case "/":
		m.mode = modeFilter
		cmd := m.filterInput.Focus()
		return m, cmd

	case "esc":
		if m.filterInput.Value() != "" {
			curName := ""
			if k, ok := m.selectedKey(); ok {
				curName = k.Name
			}
			m.filterInput.SetValue("")
			m.applyFilter(curName)
			m.syncDetailViewport(true)
		}
		return m, nil

	case "r":
		curName := ""
		if k, ok := m.selectedKey(); ok {
			curName = k.Name
		}
		return m, tea.Batch(
			loadKeysCmd(curName),
			m.setToast(toastInfo, "Liste et agent SSH rafraîchis"),
		)

	case "c":
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		if err := sshkeys.CopyToClipboard(k.RawPub); err != nil {
			return m, m.setToast(toastError, err.Error())
		}
		return m, m.setToast(toastSuccess, fmt.Sprintf("✓ Clé publique %s copiée dans le presse-papiers !", k.Name))

	case "p":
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
		msgTxt := fmt.Sprintf("✓ Permissions corrigées pour %s (pub 0644)", k.Name)
		if k.HasPrivate {
			msgTxt = fmt.Sprintf("✓ Permissions corrigées pour %s (privée 0600, pub 0644)", k.Name)
		}
		return m, tea.Batch(
			loadKeysCmd(k.Name),
			m.setToast(toastSuccess, msgTxt),
		)

	case "s", "enter":
		k, ok := m.selectedKey()
		if !ok {
			return m, nil
		}
		m.connect = newConnectModal(k)
		m.mode = modeConnect
		return m, m.connect.focusCurrent()

	case "a":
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
				loadKeysCmd(k.Name),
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

	case "n":
		m.wizard = newCreateWizard(m.sshDir)
		m.mode = modeCreate
		return m, m.wizard.focusCurrent()

	case "d":
		if _, ok := m.selectedKey(); !ok {
			return m, nil
		}
		m.deleteYes = false
		m.mode = modeDelete
		return m, nil
	}

	return m, nil
}

func (m model) handleBrowseMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	g := m.computeLayout()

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
		} else if m.cursor > 0 {
			m.cursor--
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
		return m, nil

	case tea.MouseButtonWheelDown:
		if inDetailPane {
			m.detailVP.LineDown(3)
		} else if m.cursor < len(m.filtered)-1 {
			m.cursor++
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
		return m, nil

	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		if !inDetailPane {
			row := msg.Y - g.listStartY
			if row >= 0 && row < m.listVisibleRows() {
				idx := m.listOffset + row
				if idx >= 0 && idx < len(m.filtered) && idx != m.cursor {
					m.cursor = idx
					m.ensureCursorVisible()
					m.syncDetailViewport(true)
				}
			}
		}
		return m, nil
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
			m.applyFilter("")
			m.syncDetailViewport(true)
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.applyFilter("")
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

	cmd, cancelled, submitted := m.wizard.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if submitted {
		m.busy = true
		return m, createKeyCmd(m.wizard.options())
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
			return sshSessionFinishedMsg{
				keyName: keyName,
				label:   label,
				err:     err,
			}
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
		m.deleteYes = true
		return m.performDelete(k)
	case "enter":
		if !m.deleteYes {
			m.mode = modeBrowse
			return m, nil
		}
		return m.performDelete(k)
	}
	return m, nil
}

func (m model) performDelete(k sshkeys.KeyInfo) (tea.Model, tea.Cmd) {
	m.mode = modeBrowse
	if err := sshkeys.Delete(k); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	return m, tea.Batch(
		loadKeysCmd(""),
		m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s supprimée", k.Name)),
	)
}

func (m model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Chargement..."
	}

	if m.mode == modeCreate {
		modal := m.wizard.view(m.width)
		if m.busy {
			modal = modalStyle.Render(sectionTitleStyle.Render("Génération de la clé avec ssh-keygen..."))
		}
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
	}

	if m.mode == modeConnect {
		modal := m.connect.view(m.width)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
	}

	if m.mode == modeDelete {
		modal := m.renderDeleteModal()
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
	}

	header := m.renderHeader()
	footer := m.renderFooter()
	g := m.computeLayout()

	var body string
	if g.sideBySide {
		leftPane := m.renderListPane(g.leftInnerW, g.leftInnerH)
		rightPane := m.renderDetailPane(g.rightInnerW, g.rightInnerH)
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	} else {
		leftPane := m.renderListPane(g.leftInnerW, g.leftInnerH)
		rightPane := m.renderDetailPane(g.rightInnerW, g.rightInnerH)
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

	keyLabel := "clés"
	if len(m.keys) == 1 {
		keyLabel = "clé"
	}

	left := appTitleStyle.Render(" gossh ") + "  " +
		headerMetaStyle.Render(m.sshDir) +
		headerMetaStyle.Render(fmt.Sprintf(" · %d %s", len(m.keys), keyLabel))

	if loadedCount > 0 {
		left += headerMetaStyle.Render(" · ") + headerBadgeGreen.Render(fmt.Sprintf("● %d dans l'agent", loadedCount))
	}

	return left
}

func (m model) renderListPane(innerW, innerH int) string {
	contentW := max(10, innerW-2)
	var b strings.Builder

	title := sectionTitleStyle.Render("Clés SSH")
	if m.filterInput.Value() != "" {
		title += mutedStyle.Render(fmt.Sprintf(" (%d/%d)", len(m.filtered), len(m.keys)))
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
	} else if len(m.filtered) == 0 {
		b.WriteString("\n" + mutedStyle.Render("Aucun résultat"))
	} else {
		maxRows := max(1, innerH-4)
		end := min(len(m.filtered), m.listOffset+maxRows)

		for idx := m.listOffset; idx < end; idx++ {
			k := m.keys[m.filtered[idx]]
			selected := idx == m.cursor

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
			if !k.HasPrivate {
				warnIcon = " " + dangerStyle.Render("✗")
				warnLen = 2
			} else if k.NeedsPermFix() {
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

		if len(m.filtered) > maxRows {
			b.WriteString("\n" + mutedStyle.Render(fmt.Sprintf("  %d/%d", m.cursor+1, len(m.filtered))))
		}
	}

	style := activePaneStyle
	if m.mode == modeFilter {
		style = activePaneStyle.BorderForeground(colorAccent)
	}
	return style.Width(innerW).Height(innerH).Render(b.String())
}

func (m model) renderDetailPane(innerW, innerH int) string {
	contentW := max(20, innerW-2)
	k, ok := m.selectedKey()
	if !ok {
		empty := sectionTitleStyle.Render("Détails") + "\n\n" +
			mutedStyle.Render("Sélectionne une clé ou appuie sur ") +
			helpKeyStyle.Render("n") +
			mutedStyle.Render(" pour en créer une nouvelle.")
		return paneStyle.Width(innerW).Height(innerH).Render(empty)
	}

	// En-tête fixe du panneau détail + indicateur de scroll si le contenu déborde
	scrollBadge := ""
	if m.detailVP.TotalLineCount() > m.detailVP.Height {
		pct := int(m.detailVP.ScrollPercent() * 100)
		scrollBadge = mutedStyle.Render(fmt.Sprintf("↕ %d%%", pct))
	}

	titleLeft := hostNameStyle.Render(k.Name) + "  " + mutedStyle.Render(truncate(k.PubPath, max(12, contentW-utf8.RuneCountInString(k.Name)-12)))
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

func (m model) buildDetailBody(contentW int) string {
	k, ok := m.selectedKey()
	if !ok {
		return ""
	}

	var b strings.Builder
	maxValW := max(12, contentW-14)

	commentVal := truncate(k.Comment, maxValW)
	if commentVal == "" {
		commentVal = mutedStyle.Render("(aucun)")
	}

	pubPermStr := mutedStyle.Render(fmt.Sprintf("%04o", k.PubPerm))
	if k.PubPerm != 0o644 {
		pubPermStr = warningStyle.Render(fmt.Sprintf("%04o (recommandé : 0644 · p pour corriger)", k.PubPerm))
	}

	privVal := dangerStyle.Render("✗ absente")
	if k.HasPrivate {
		if k.PrivPerm != 0o600 {
			privVal = warningStyle.Render(fmt.Sprintf("! présente (%04o · p pour corriger -> 0600)", k.PrivPerm))
		} else {
			privVal = successStyle.Render(fmt.Sprintf("✓ présente (%04o)", k.PrivPerm))
		}
	}

	agentVal := mutedStyle.Render("indisponible")
	switch k.AgentStatus {
	case sshkeys.AgentLoaded:
		agentVal = successStyle.Render("✓ chargée dans ssh-agent")
	case sshkeys.AgentNotLoaded:
		agentVal = mutedStyle.Render("✗ non chargée  (a pour charger)")
	}

	b.WriteString(labelStyle.Render("Type") + keyTypeBadgeStyle.Render(k.Type) + "\n")
	b.WriteString(labelStyle.Render("Commentaire") + commentVal + "\n")
	b.WriteString(labelStyle.Render("Empreinte") + fingerprintStyle.Render(truncate(k.Fingerprint, maxValW)) + "\n")
	b.WriteString(labelStyle.Render("Permissions") + pubPermStr + "\n")
	b.WriteString(labelStyle.Render("Modifiée le") + mutedStyle.Render(k.ModTime.Format("2006-01-02 15:04:05")) + "\n")
	b.WriteString(labelStyle.Render("Clé privée") + privVal + "\n")
	b.WriteString(labelStyle.Render("Agent SSH") + agentVal + "\n")

	// Section ~/.ssh/config
	b.WriteString("\n" + sectionTitleStyle.Render("Utilisée dans ~/.ssh/config"))
	if !k.ConfigExists {
		b.WriteString(" " + mutedStyle.Render("(fichier absent)") + "\n")
	} else if len(k.ConfigUsages) == 0 {
		b.WriteString(" " + mutedStyle.Render("(aucun hôte configuré)") + "\n")
	} else {
		b.WriteString(mutedStyle.Render(fmt.Sprintf(" (%d · Entrée/s pour SSH)", len(k.ConfigUsages))) + "\n")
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

	// Clé publique complète (scrollable grâce au viewport !)
	b.WriteString("\n" + sectionTitleStyle.Render("Clé publique") + " " + mutedStyle.Render("(c pour copier)") + "\n")
	wrapW := max(20, contentW-4)
	wrapped := wrapAllText(k.RawPub, wrapW)
	b.WriteString(pubKeyBoxStyle.Width(contentW - 2).Render(wrapped))

	return b.String()
}

func (m model) renderDeleteModal() string {
	k, ok := m.selectedKey()
	if !ok {
		return ""
	}

	var b strings.Builder
	b.WriteString(dangerStyle.Render("Supprimer la clé SSH ?") + "\n\n")
	b.WriteString("Tu es sur le point de supprimer définitivement :\n")
	b.WriteString("  • " + hostNameStyle.Render(k.PubPath) + "\n")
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

	return dangerModalStyle.Width(min(62, max(44, m.width-6))).Render(b.String())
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
		}, "  ")
	} else {
		agentLabel := "agent"
		permPair := helpPair("p", "perms")
		if k, ok := m.selectedKey(); ok {
			if k.AgentStatus == sshkeys.AgentLoaded {
				agentLabel = "décharger"
			} else if k.HasPrivate {
				agentLabel = "charger"
			}
			if k.NeedsPermFix() {
				permPair = warningStyle.Render("[p]") + " " + warningStyle.Render("fix perms")
			}
		}
		help = strings.Join([]string{
			helpPair("↑/↓", "naviguer"),
			helpPair("Entrée/s", "SSH"),
			helpPair("c", "copier"),
			helpPair("a", agentLabel),
			permPair,
			helpPair("n", "créer"),
			helpPair("d", "suppr"),
			helpPair("/", "filtrer"),
			helpPair("J/K", "scroll"),
			helpPair("q", "quitter"),
		}, "  ")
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
