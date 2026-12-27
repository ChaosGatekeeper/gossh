package tui

import (
	"fmt"
	"gossh/internal/sshkeys"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

func (m model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Chargement..."
	}

	if m.mode == modeSplash {
		return m.splash.view(m.width, m.height)
	}

	if modal := m.renderActiveModal(); modal != "" {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
	}

	header := m.renderHeader()
	footer := m.renderFooter()
	g := m.computeLayout()

	var leftPane, rightPane string
	switch m.tab {
	case tabHosts:
		leftPane = m.renderHostListPane(g.leftInnerW, g.leftInnerH)
		rightPane = m.renderHostDetailPane(g.rightInnerW, g.rightInnerH)
	case tabServers:
		leftPane = m.renderServerListPane(g.leftInnerW, g.leftInnerH)
		rightPane = m.renderServerDetailPane(g.rightInnerW, g.rightInnerH)
	default:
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

func (m model) renderActiveModal() string {
	switch m.mode {
	case modeActions:
		return m.palette.view(m.width)
	case modeHelp:
		return renderHelpModal(m.width)
	case modeCreate:
		if m.busy {
			return modalStyle.Render(sectionTitleStyle.Render("Génération de la clé avec ssh-keygen..."))
		}
		return m.wizard.view(m.width)
	case modeConnect:
		return m.connect.view(m.width)
	case modeTunnel:
		return m.tunnel.view(m.width)
	case modeMultiTunnel:
		return m.multiTunnel.view(m.width)
	case modeAddHost:
		return m.addHost.view(m.width)
	case modeDeploy:
		return m.deploy.view(m.width)
	case modeTest:
		return m.testConn.view(m.width)
	case modeDelete:
		return m.renderDeleteKeyModal()
	case modeDeleteHost:
		return m.renderDeleteHostModal()
	case modeDeleteTunnel:
		return m.renderDeleteTunnelModal()
	default:
		return ""
	}
}

func (m model) renderHeader() string {
	loadedCount := 0
	for _, k := range m.keys {
		if k.AgentStatus == sshkeys.AgentLoaded {
			loadedCount++
		}
	}

	concreteServers := 0
	for _, h := range m.hosts {
		if !h.IsWildcard {
			concreteServers++
		}
	}

	keysLabel := fmt.Sprintf("Clés (%d)", len(m.keys))
	hostsLabel := fmt.Sprintf("Hôtes (%d)", len(m.hosts))
	serversLabel := fmt.Sprintf("Serveurs (%d)", concreteServers)

	keysTab := inactiveTabStyle.Render(keysLabel)
	hostsTab := inactiveTabStyle.Render(hostsLabel)
	serversTab := inactiveTabStyle.Render(serversLabel)
	switch m.tab {
	case tabKeys:
		keysTab = activeTabStyle.Render(keysLabel)
	case tabHosts:
		hostsTab = activeTabStyle.Render(hostsLabel)
	case tabServers:
		serversTab = activeTabStyle.Render(serversLabel)
	}

	line := renderBrand() + "  " + keysTab + " " + hostsTab + " " + serversTab + "   " + headerMetaStyle.Render(m.sshDir)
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
	b.WriteString(m.renderFilterBar(contentW))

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
			b.WriteString(renderKeyRow(k, idx == m.keyCursor, contentW))
			if idx < end-1 {
				b.WriteString("\n")
			}
		}

		if len(m.filteredKeys) > maxRows {
			b.WriteString("\n" + mutedStyle.Render(fmt.Sprintf("  %d/%d", m.keyCursor+1, len(m.filteredKeys))))
		}
	}

	return m.listPaneStyle().Width(innerW).Height(innerH).Render(b.String())
}

func renderKeyRow(k sshkeys.KeyInfo, selected bool, contentW int) string {
	cursor := "  "
	if selected {
		cursor = "▸ "
	}

	agentDot := " "
	if k.AgentStatus == sshkeys.AgentLoaded {
		agentDot = successStyle.Render("●")
	}

	warnIcon, warnLen := "", 0
	switch k.Audit.Level {
	case sshkeys.HealthRisk:
		warnIcon, warnLen = " "+dangerStyle.Render("✗"), 2
	case sshkeys.HealthWarn:
		warnIcon, warnLen = " "+warningStyle.Render("!"), 2
	}

	typeTag := k.ShortType
	availName := max(6, contentW-5-utf8.RuneCountInString(typeTag)-warnLen)
	displayName := truncate(k.Name, availName)
	padSpaces := max(1, contentW-4-utf8.RuneCountInString(displayName)-utf8.RuneCountInString(typeTag)-warnLen)

	if selected {
		return agentDot + " " + selectedItemStyle.Render(cursor+displayName+strings.Repeat(" ", padSpaces)+typeTag) + warnIcon
	}
	return agentDot + " " + normalItemStyle.Render(cursor+displayName) +
		strings.Repeat(" ", padSpaces) + keyTypeBadgeStyle.Render(typeTag) + warnIcon
}

func (m model) renderHostListPane(innerW, innerH int) string {
	contentW := max(10, innerW-2)
	var b strings.Builder

	title := sectionTitleStyle.Render("Hôtes ~/.ssh/config")
	if m.filterInput.Value() != "" {
		title += mutedStyle.Render(fmt.Sprintf(" (%d/%d)", len(m.filteredHosts), len(m.hosts)))
	}
	b.WriteString(title + "\n")
	b.WriteString(m.renderFilterBar(contentW))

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

			availHost := max(6, contentW-3-utf8.RuneCountInString(tag))
			displayHost := truncate(h.Host, availHost)
			padSpaces := max(1, contentW-2-utf8.RuneCountInString(displayHost)-utf8.RuneCountInString(tag))

			if selected {
				b.WriteString(selectedItemStyle.Render(cursor + displayHost + strings.Repeat(" ", padSpaces) + tag))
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

	return m.listPaneStyle().Width(innerW).Height(innerH).Render(b.String())
}

func (m model) renderServerListPane(innerW, innerH int) string {
	contentW := max(10, innerW-2)
	var b strings.Builder

	title := sectionTitleStyle.Render("Serveurs & Tunnels")
	if m.filterInput.Value() != "" {
		title += mutedStyle.Render(fmt.Sprintf(" (%d)", len(m.serverItems)))
	}
	b.WriteString(title + "\n")
	b.WriteString(m.renderFilterBar(contentW))

	if len(m.serverItems) == 0 {
		b.WriteString("\n" + mutedStyle.Render("Aucun serveur ni tunnel") + "\n")
		b.WriteString(helpPair("n", "nouveau multi-tunnel"))
	} else {
		maxRows := max(2, innerH-6)
		end := min(len(m.serverItems), m.serverOffset+maxRows)

		var lastKind serverItemKind = -1
		for idx := m.serverOffset; idx < end; idx++ {
			item := m.serverItems[idx]
			if item.kind != lastKind {
				if lastKind != -1 {
					b.WriteString("\n")
				}
				if item.kind == serverItemTunnel {
					b.WriteString(mutedStyle.Render("TUNNELS & HISTORIQUE") + "\n")
				} else {
					b.WriteString(mutedStyle.Render("SERVEURS RAPIDES") + "\n")
				}
				lastKind = item.kind
			}

			selected := idx == m.serverCursor
			cursor := "  "
			if selected {
				cursor = "▸ "
			}

			if item.kind == serverItemTunnel {
				t := m.tunnels[item.index]
				tag := fmt.Sprintf("%dp", len(t.Forwards))
				avail := max(6, contentW-5-utf8.RuneCountInString(tag))
				name := truncate(t.Name, avail)
				pad := max(1, contentW-4-utf8.RuneCountInString(name)-utf8.RuneCountInString(tag))
				if selected {
					b.WriteString(hostNameStyle.Render("⇄") + " " + selectedItemStyle.Render(cursor+name+strings.Repeat(" ", pad)+tag))
				} else {
					b.WriteString(hostNameStyle.Render("⇄") + " " + normalItemStyle.Render(cursor+name) + strings.Repeat(" ", pad) + keyTypeBadgeStyle.Render(tag))
				}
			} else {
				h := m.hosts[item.index]
				tag := truncate(formatTarget(h.User, h.HostName, h.Port), max(8, contentW/2))
				avail := max(6, contentW-3-utf8.RuneCountInString(tag))
				alias := truncate(h.FirstAlias(), avail)
				pad := max(1, contentW-2-utf8.RuneCountInString(alias)-utf8.RuneCountInString(tag))
				if selected {
					b.WriteString(selectedItemStyle.Render(cursor + alias + strings.Repeat(" ", pad) + tag))
				} else {
					b.WriteString(normalItemStyle.Render(cursor+alias) + strings.Repeat(" ", pad) + mutedStyle.Render(tag))
				}
			}
			if idx < end-1 {
				b.WriteString("\n")
			}
		}

		if len(m.serverItems) > maxRows {
			b.WriteString("\n" + mutedStyle.Render(fmt.Sprintf("  %d/%d", m.serverCursor+1, len(m.serverItems))))
		}
	}

	return m.listPaneStyle().Width(innerW).Height(innerH).Render(b.String())
}

func (m model) renderServerDetailPane(innerW, innerH int) string {
	contentW := max(20, innerW-2)
	item, ok := m.selectedServerItem()
	if !ok {
		empty := sectionTitleStyle.Render("Lanceur rapide") + "\n\n" +
			mutedStyle.Render("Appuie sur ") + helpKeyStyle.Render("n") +
			mutedStyle.Render(" pour créer un tunnel simple ou multi-ports (sauvegardé dans ~/.ssh/gossh.toml).")
		return paneStyle.Width(innerW).Height(innerH).Render(empty)
	}

	var titleLeft string
	if item.kind == serverItemTunnel {
		t := m.tunnels[item.index]
		titleLeft = hostNameStyle.Render("⇄ "+t.Name) + "  " + mutedStyle.Render("~/.ssh/gossh.toml")
	} else {
		h := m.hosts[item.index]
		titleLeft = hostNameStyle.Render(h.FirstAlias()) + "  " + mutedStyle.Render(formatTarget(h.User, h.HostName, h.Port))
	}
	return m.renderViewportPane(titleLeft, innerW, innerH, contentW)
}

func (m model) buildServerDetailBody(contentW int) string {
	item, ok := m.selectedServerItem()
	if !ok {
		return ""
	}

	var b strings.Builder

	if item.kind == serverItemTunnel {
		t := m.tunnels[item.index]
		hostDisplay := hostNameStyle.Render(t.Host)
		if h, found := m.findHostByAlias(t.Host); found {
			hostDisplay += "  " + mutedStyle.Render("("+formatTarget(h.User, h.HostName, h.Port)+")")
		}

		b.WriteString(labelStyle.Render("Serveur") + hostDisplay + "\n")
		b.WriteString(labelStyle.Render("Utilisations") + mutedStyle.Render(fmt.Sprintf("%d fois", t.UseCount)) + "\n")
		if !t.LastUsed.IsZero() {
			b.WriteString(labelStyle.Render("Dernier test") + mutedStyle.Render(t.LastUsed.Local().Format("2006-01-02 15:04:05")) + "\n")
		}

		b.WriteString("\n" + sectionTitleStyle.Render(fmt.Sprintf("Redirections de ports (%d)", len(t.Forwards))) + "\n")
		for i, r := range t.Forwards {
			b.WriteString(fmt.Sprintf("  %s %s %s %s\n",
				mutedStyle.Render(fmt.Sprintf("%d.", i+1)),
				hostNameStyle.Render("localhost:"+r.LocalPort),
				mutedStyle.Render("→"),
				keyTypeBadgeStyle.Render(r.RemoteHost+":"+r.RemotePort),
			))
		}

		parts := []string{"ssh -N -o ExitOnForwardFailure=yes"}
		for _, spec := range t.Specs() {
			parts = append(parts, "-L "+spec)
		}
		parts = append(parts, t.Host)
		b.WriteString("\n" + sectionTitleStyle.Render("Commande générée") + "\n")
		b.WriteString(pubKeyBoxStyle.Width(contentW-2).Render(wrapAllText(strings.Join(parts, " "), max(20, contentW-6))) + "\n")

		b.WriteString("\n" + sectionTitleStyle.Render("Actions rapides") + "\n")
		b.WriteString("  " + shortcutBadgeStyle.Render("[Entrée/f]") + " " + normalItemStyle.Render("Relancer ce multi-tunnel") + "\n")
		b.WriteString("  " + shortcutBadgeStyle.Render("[e]") + "        " + mutedStyle.Render("Éditer les ports dans ~/.ssh/gossh.toml") + "\n")
		b.WriteString("  " + shortcutBadgeStyle.Render("[s]") + "        " + mutedStyle.Render("Ouvrir une session SSH sur "+t.Host) + "\n")
		b.WriteString("  " + shortcutBadgeStyle.Render("[d]") + "        " + dangerStyle.Render("Supprimer de l'historique") + "\n")
		return b.String()
	}

	h := m.hosts[item.index]
	alias := h.FirstAlias()
	b.WriteString(labelStyle.Render("Serveur") + keyTypeBadgeStyle.Render(formatTarget(h.User, h.HostName, h.Port)) + "\n")
	if h.ProxyJump != "" {
		b.WriteString(labelStyle.Render("ProxyJump") + normalItemStyle.Render(h.ProxyJump) + "\n")
	}
	if h.PrimaryKeyName != "" {
		keyLine := fingerprintStyle.Render(h.PrimaryKeyName)
		if k, ok := m.findKeyByName(h.PrimaryKeyName); ok {
			keyLine += "  " + renderHealthBadge(k.Audit.Level)
			if k.AgentStatus == sshkeys.AgentLoaded {
				keyLine += " · " + successStyle.Render("● agent")
			}
		}
		b.WriteString(labelStyle.Render("Clé SSH") + keyLine + "\n")
	}

	// Liste les tunnels enregistrés pour ce serveur
	var linked []int
	for i, t := range m.tunnels {
		if t.Host == alias {
			linked = append(linked, i)
		}
	}
	b.WriteString("\n" + sectionTitleStyle.Render("Tunnels enregistrés pour ce serveur"))
	if len(linked) == 0 {
		b.WriteString(" " + mutedStyle.Render("(aucun · f pour créer)") + "\n")
	} else {
		b.WriteString(mutedStyle.Render(fmt.Sprintf(" (%d)", len(linked))) + "\n")
		for _, idx := range linked {
			t := m.tunnels[idx]
			b.WriteString("  " + hostNameStyle.Render("⇄ "+t.Name) + mutedStyle.Render(" · "+strings.Join(t.Specs(), ", ")) + "\n")
		}
	}

	b.WriteString("\n" + sectionTitleStyle.Render("Lanceur rapide") + "\n")
	b.WriteString("  " + shortcutBadgeStyle.Render("[Entrée/s]") + " " + normalItemStyle.Render("Connexion SSH immédiate (ssh "+alias+")") + "\n")
	b.WriteString("  " + shortcutBadgeStyle.Render("[f]") + "        " + normalItemStyle.Render("Créer / lancer un multi-tunnel (-L)") + "\n")
	b.WriteString("  " + shortcutBadgeStyle.Render("[t]") + "        " + mutedStyle.Render("Test rapide d'authentification") + "\n")
	return b.String()
}

func (m model) renderDeleteTunnelModal() string {
	item, ok := m.selectedServerItem()
	if !ok || item.kind != serverItemTunnel {
		return ""
	}
	t := m.tunnels[item.index]
	body := fmt.Sprintf("Le profil suivant sera retiré de ~/.ssh/gossh.toml :\n  • %s (%s · %d port(s))\n",
		hostNameStyle.Render(t.Name), keyTypeBadgeStyle.Render(t.Host), len(t.Forwards))
	return m.renderConfirmDangerModal("Supprimer ce tunnel de l'historique ?", body)
}

func (m model) renderFilterBar(contentW int) string {
	var line string
	if m.mode == modeFilter || m.filterInput.Value() != "" {
		m.filterInput.Width = max(8, contentW-4)
		line = m.filterInput.View()
	} else {
		line = mutedStyle.Render("/ pour filtrer...")
	}
	return line + "\n" + mutedStyle.Render(strings.Repeat("─", contentW)) + "\n"
}

func (m model) listPaneStyle() lipgloss.Style {
	if m.mode == modeFilter {
		return activePaneStyle.BorderForeground(colorYellow)
	}
	return activePaneStyle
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

	pathDisplay := k.PubPath
	if !k.HasPub {
		pathDisplay = k.PrivPath
	}

	titleLeft := hostNameStyle.Render(k.Name) + "  " + renderHealthBadge(k.Audit.Level) + "  " +
		mutedStyle.Render(truncate(pathDisplay, max(10, contentW-utf8.RuneCountInString(k.Name)-26)))
	return m.renderViewportPane(titleLeft, innerW, innerH, contentW)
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

	relSrc := h.Source
	if rel, err := filepath.Rel(m.sshDir, h.Source); err == nil && !strings.HasPrefix(rel, "..") {
		relSrc = "~/.ssh/" + rel
	}

	titleLeft := hostNameStyle.Render(h.Host) + "  " + mutedStyle.Render(relSrc)
	return m.renderViewportPane(titleLeft, innerW, innerH, contentW)
}

func (m model) renderViewportPane(titleLeft string, innerW, innerH, contentW int) string {
	headerLine := titleLeft
	if m.detailVP.TotalLineCount() > m.detailVP.Height {
		scrollBadge := mutedStyle.Render(fmt.Sprintf("↕ %d%%", int(m.detailVP.ScrollPercent()*100)))
		gap := max(1, contentW-lipgloss.Width(titleLeft)-lipgloss.Width(scrollBadge))
		headerLine = titleLeft + strings.Repeat(" ", gap) + scrollBadge
	}

	body := headerLine + "\n" + mutedStyle.Render(strings.Repeat("─", contentW)) + "\n" + m.detailVP.View()
	return paneStyle.Width(innerW).Height(innerH).Render(body)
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

	b.WriteString("\n" + sectionTitleStyle.Render("Utilisée dans ~/.ssh/config"))
	if !k.ConfigExists {
		b.WriteString(" " + mutedStyle.Render("(fichier absent · h pour ajouter)") + "\n")
	} else if len(k.ConfigUsages) == 0 {
		b.WriteString(" " + mutedStyle.Render("(aucun hôte · h pour ajouter)") + "\n")
	} else {
		b.WriteString(mutedStyle.Render(fmt.Sprintf(" (%d)", len(k.ConfigUsages))) + "\n")
		mainConfig := filepath.Join(m.sshDir, "config")
		for _, u := range k.ConfigUsages {
			src := ""
			if u.Source != mainConfig {
				if rel, err := filepath.Rel(m.sshDir, u.Source); err == nil && !strings.HasPrefix(rel, "..") {
					src = mutedStyle.Render("  [" + rel + "]")
				}
			}
			b.WriteString("  " + hostNameStyle.Render(u.Host) + mutedStyle.Render(" → ") +
				keyTypeBadgeStyle.Render(formatTarget(u.User, u.HostName, u.Port)) + src + "\n")
		}
	}

	if k.HasPub {
		b.WriteString("\n" + sectionTitleStyle.Render("Clé publique") + " " + mutedStyle.Render("(c pour copier)") + "\n")
		b.WriteString(pubKeyBoxStyle.Width(contentW - 2).Render(wrapAllText(k.RawPub, max(20, contentW-4))))
	}

	return b.String()
}

func (m model) buildHostDetailBody(contentW int) string {
	h, ok := m.selectedHost()
	if !ok {
		return ""
	}

	var b strings.Builder

	hostName := mutedStyle.Render("(non défini)")
	if h.HostName != "" {
		hostName = keyTypeBadgeStyle.Render(h.HostName)
	}
	userVal := mutedStyle.Render("(utilisateur courant)")
	if h.User != "" {
		userVal = h.User
	}
	portVal := mutedStyle.Render("22 (défaut)")
	if h.Port != "" {
		portVal = h.Port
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

	b.WriteString("\n" + sectionTitleStyle.Render("Clé SSH associée") + "\n")
	if len(h.IdentityFiles) == 0 {
		b.WriteString("  " + mutedStyle.Render("Aucune IdentityFile explicite (utilise l'agent ou les clés par défaut)") + "\n")
	} else {
		for _, idFile := range h.IdentityFiles {
			b.WriteString("  " + fingerprintStyle.Render(idFile))
			if h.PrimaryKeyName != "" {
				if k, found := m.findKeyByName(h.PrimaryKeyName); found {
					agentStr := ""
					if k.AgentStatus == sshkeys.AgentLoaded {
						agentStr = " · " + successStyle.Render("● agent")
					}
					b.WriteString("  " + renderHealthBadge(k.Audit.Level) + agentStr)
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
		if h.InMainConfig {
			b.WriteString("  " + shortcutBadgeStyle.Render("[e]") + " " + mutedStyle.Render("Éditer ce bloc dans ~/.ssh/config") + "\n")
		}
		b.WriteString("  " + shortcutBadgeStyle.Render("[x]") + " " + mutedStyle.Render("Purger de ~/.ssh/known_hosts") + "\n")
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

	var details strings.Builder
	details.WriteString("Tu es sur le point de supprimer définitivement :\n")
	if k.HasPub {
		details.WriteString("  • " + hostNameStyle.Render(k.PubPath) + "\n")
	}
	if k.HasPrivate {
		details.WriteString("  • " + dangerStyle.Render(k.PrivPath) + " " + mutedStyle.Render("(clé privée)") + "\n")
	}
	if len(k.ConfigUsages) > 0 {
		details.WriteString("\n" + warningStyle.Render(fmt.Sprintf("! Attention : référencée par %d hôte(s) dans ~/.ssh/config", len(k.ConfigUsages))) + "\n")
	}
	return m.renderConfirmDangerModal("Supprimer la clé SSH ?", details.String())
}

func (m model) renderDeleteHostModal() string {
	h, ok := m.selectedHost()
	if !ok {
		return ""
	}

	var details strings.Builder
	details.WriteString("Le bloc suivant sera retiré de ~/.ssh/config :\n")
	details.WriteString("  • " + hostNameStyle.Render("Host "+h.Host))
	if h.HostName != "" {
		details.WriteString(mutedStyle.Render(" → ") + keyTypeBadgeStyle.Render(formatTarget(h.User, h.HostName, h.Port)))
	}
	details.WriteString("\n" + mutedStyle.Render("(Tes fichiers de clés SSH ne seront pas supprimés.)") + "\n")
	return m.renderConfirmDangerModal("Supprimer cet hôte de ~/.ssh/config ?", details.String())
}

func (m model) renderConfirmDangerModal(title, body string) string {
	cancelBtn := activeButtonStyle.Render("Annuler")
	deleteBtn := inactiveButtonStyle.Render("Supprimer")
	if m.deleteYes {
		cancelBtn = inactiveButtonStyle.Render("Annuler")
		deleteBtn = dangerButtonStyle.Render("Supprimer")
	}

	content := dangerStyle.Render(title) + "\n\n" + body + "\n" +
		cancelBtn + "   " + deleteBtn + "\n\n" +
		helpPair("←/→", "choisir") + "  " + helpPair("Entrée", "valider") + "  " + helpPair("Esc", "annuler")
	return dangerModalStyle.Padding(1, 3).Width(min(64, max(46, m.width-6))).Render(content)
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
			helpPair("Tab", "serveurs"),
			helpPair("↑/↓", "nav"),
			helpPair("Entrée", "actions"),
			helpPair("n", "+hôte"),
			helpPair("/", "filtrer"),
			helpPair("?", "aide"),
			helpPair("q", "quitter"),
		}, "   ")
	} else if m.tab == tabServers {
		if item, ok := m.selectedServerItem(); ok && item.kind == serverItemTunnel {
			help = strings.Join([]string{
				helpPair("Tab", "clés"),
				helpPair("Entrée", "relancer"),
				helpPair("e", "éditer"),
				helpPair("n", "+tunnel"),
				helpPair("d", "suppr"),
				helpPair("/", "filtrer"),
				helpPair("?", "aide"),
				helpPair("q", "quitter"),
			}, "   ")
		} else {
			help = strings.Join([]string{
				helpPair("Tab", "clés"),
				helpPair("Entrée", "SSH"),
				helpPair("f", "+tunnel"),
				helpPair("t", "tester"),
				helpPair("/", "filtrer"),
				helpPair("?", "aide"),
				helpPair("q", "quitter"),
			}, "   ")
		}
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
