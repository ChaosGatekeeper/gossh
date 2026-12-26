package tui

import (
	"fmt"
	"gossh/internal/sshkeys"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type uiMode int

const (
	modeBrowse uiMode = iota
	modeFilter
	modeCreate
	modeDelete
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

type clearToastMsg struct {
	id int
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
	wizard      createWizard
	deleteYes   bool
	toast       string
	toastKind   toastKind
	toastID     int
	busy        bool
}

// Run lance l'interface interactive plein écran Bubble Tea.
func Run() error {
	m := initialModel()
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func initialModel() model {
	fi := textinput.New()
	fi.Placeholder = "filtrer par nom, type, commentaire, host..."
	fi.Prompt = "/ "
	fi.CharLimit = 64

	return model{
		mode:        modeBrowse,
		filterInput: fi,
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

func (m *model) listVisibleRows() int {
	h := m.height - 9
	if h < 4 {
		return 4
	}
	return h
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

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureCursorVisible()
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

	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = ""
			m.toastKind = toastNone
		}
		return m, nil
	}

	// Gestion par mode
	switch m.mode {
	case modeCreate:
		return m.updateCreate(msg)
	case modeDelete:
		return m.updateDelete(msg)
	case modeFilter:
		return m.updateFilter(msg)
	default:
		return m.updateBrowse(msg)
	}
}

func (m model) updateBrowse(msg tea.Msg) (tea.Model, tea.Cmd) {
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
		}
		return m, nil

	case "down", "j":
		if m.cursor < len(m.filtered)-1 {
			m.cursor++
			m.ensureCursorVisible()
		}
		return m, nil

	case "g", "home":
		m.cursor = 0
		m.ensureCursorVisible()
		return m, nil

	case "G", "end":
		if len(m.filtered) > 0 {
			m.cursor = len(m.filtered) - 1
			m.ensureCursorVisible()
		}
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
		// ExecProcess libère momentanément le terminal pour une éventuelle demande de passphrase.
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
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.applyFilter("")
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

	if m.mode == modeDelete {
		modal := m.renderDeleteModal()
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
	}

	header := m.renderHeader()
	footer := m.renderFooter()

	// Hauteur disponible pour les panneaux centraux
	bodyHeight := m.height - lipgloss.Height(header) - lipgloss.Height(footer) - 2
	if bodyHeight < 8 {
		bodyHeight = 8
	}

	var body string
	if m.width >= 82 {
		leftOuterW := max(28, min(38, m.width*34/100))
		rightOuterW := m.width - leftOuterW - 1

		leftPane := m.renderListPane(leftOuterW-2, bodyHeight)
		rightPane := m.renderDetailPane(rightOuterW-2, bodyHeight)
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	} else {
		// Terminal étroit : empile la liste au-dessus et le détail en dessous
		topH := max(6, bodyHeight/2)
		botH := max(6, bodyHeight-topH)
		leftPane := m.renderListPane(m.width-2, topH)
		rightPane := m.renderDetailPane(m.width-2, botH)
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
	contentW := max(10, innerW-2) // padding horizontal = 1 de chaque côté
	var b strings.Builder

	title := sectionTitleStyle.Render("Clés SSH")
	if m.filterInput.Value() != "" {
		title += mutedStyle.Render(fmt.Sprintf(" (%d/%d)", len(m.filtered), len(m.keys)))
	}
	b.WriteString(title + "\n")

	// Barre de filtre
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
			} else if k.PrivInsecure {
				warnIcon = " " + warningStyle.Render("!")
				warnLen = 2
			}

			typeTag := k.ShortType
			// Espace réservé : cursor(2) + agentDot(1) + space(1) + name + space(1) + typeTag + warnLen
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

	var b strings.Builder

	// Titre clé
	b.WriteString(hostNameStyle.Render(k.Name) + "  " + mutedStyle.Render(k.PubPath) + "\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("─", contentW)) + "\n")

	// Métadonnées
	maxValW := max(12, contentW-14)

	commentVal := truncate(k.Comment, maxValW)
	if commentVal == "" {
		commentVal = mutedStyle.Render("(aucun)")
	}

	privVal := dangerStyle.Render("✗ absente")
	if k.HasPrivate {
		if k.PrivInsecure {
			privVal = warningStyle.Render(fmt.Sprintf("! présente (%04o - recommandé : 0600)", k.PrivPerm))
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
	b.WriteString(labelStyle.Render("Permissions") + mutedStyle.Render(fmt.Sprintf("%04o", k.PubPerm)) + "\n")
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

	// Aperçu clé publique (si assez de hauteur)
	usedLines := strings.Count(b.String(), "\n")
	if innerH-usedLines >= 5 {
		b.WriteString("\n" + sectionTitleStyle.Render("Clé publique") + " " + mutedStyle.Render("(c pour copier)") + "\n")
		wrapW := max(20, contentW-4)
		maxPubLines := max(2, innerH-usedLines-4)
		wrapped := wrapText(k.RawPub, wrapW, maxPubLines)
		b.WriteString(pubKeyBoxStyle.Width(contentW - 2).Render(wrapped))
	}

	return paneStyle.Width(innerW).Height(innerH).Render(b.String())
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
		agentLabel := "agent ±"
		if k, ok := m.selectedKey(); ok {
			if k.AgentStatus == sshkeys.AgentLoaded {
				agentLabel = "décharger agent"
			} else if k.HasPrivate {
				agentLabel = "charger agent"
			}
		}
		help = strings.Join([]string{
			helpPair("↑/↓", "naviguer"),
			helpPair("/", "filtrer"),
			helpPair("c", "copier"),
			helpPair("a", agentLabel),
			helpPair("n", "créer"),
			helpPair("d", "supprimer"),
			helpPair("r", "rafraîchir"),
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

func wrapText(s string, width, maxLines int) string {
	if width <= 0 {
		return s
	}
	runes := []rune(s)
	var lines []string
	for len(runes) > 0 && len(lines) < maxLines {
		n := min(width, len(runes))
		line := string(runes[:n])
		runes = runes[n:]
		if len(lines) == maxLines-1 && len(runes) > 0 && n > 1 {
			line = string([]rune(line)[:n-1]) + "…"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
