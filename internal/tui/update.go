package tui

import (
	"fmt"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
	"gossh/internal/tunnelstore"

	tea "github.com/charmbracelet/bubbletea"
)

func (m model) routeByMode(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeSplash:
		return m.updateSplash(msg)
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
	case modeDeleteTunnel:
		return m.updateDeleteTunnel(msg)
	case modeConnect:
		return m.updateConnect(msg)
	case modeTunnel:
		return m.updateTunnel(msg)
	case modeMultiTunnel:
		return m.updateMultiTunnel(msg)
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

func (m model) updateSplash(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		// Toute touche passe le splash instantanément
		m.mode = modeBrowse
		m.syncDetailViewport(true)
		return m, nil
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress {
			m.mode = modeBrowse
			m.syncDetailViewport(true)
		}
		return m, nil
	}
	return m, nil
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

	case "tab":
		m.tab = (m.tab + 1) % 3
		m.syncDetailViewport(true)
		return m, nil

	case "shift+tab":
		m.tab = (m.tab + 2) % 3
		m.syncDetailViewport(true)
		return m, nil

	case "up", "k":
		m.moveCursor(-1)
		return m, nil

	case "down", "j":
		m.moveCursor(1)
		return m, nil

	case "home":
		m.jumpCursor(0)
		return m, nil

	case "end":
		m.jumpCursorEnd()
		return m, nil

	case "pgdown", "ctrl+d":
		m.detailVP.LineDown(3)
		return m, nil

	case "pgup", "ctrl+u":
		m.detailVP.LineUp(3)
		return m, nil

	case "/":
		m.mode = modeFilter
		return m, m.filterInput.Focus()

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
		if m.tab == tabServers {
			return m.activateServerItem()
		}
		return m.openCurrentPalette()

	case "n":
		switch m.tab {
		case tabKeys:
			m.wizard = newCreateWizard(m.sshDir)
			m.mode = modeCreate
			return m, m.wizard.focusCurrent()
		case tabServers:
			return m.openMultiTunnelForSelection()
		default:
			return m.executeAction(actionHostAdd)
		}
	}

	if m.tab == tabServers {
		return m.handleServersShortcut(keyMsg.String())
	}

	if act := directShortcutAction(m.tab, keyMsg.String()); act != actionNone {
		return m.executeAction(act)
	}
	return m, nil
}

func (m model) activateServerItem() (tea.Model, tea.Cmd) {
	item, ok := m.selectedServerItem()
	if !ok {
		return m, nil
	}
	if item.kind == serverItemTunnel {
		return m.launchTunnelProfile(m.tunnels[item.index])
	}
	h := m.hosts[item.index]
	alias := h.FirstAlias()
	return m, tea.ExecProcess(sshkeys.SSHConnectHostCmd(alias), func(err error) tea.Msg {
		return sshSessionFinishedMsg{keyName: h.PrimaryKeyName, label: alias, err: err}
	})
}

func (m model) launchTunnelProfile(p tunnelstore.TunnelProfile) (tea.Model, tea.Cmd) {
	_ = tunnelstore.RecordUsage(m.sshDir, p)
	cmd := sshkeys.SSHMultiTunnelCmd(p.Host, p.Specs())
	label := p.AutoName()
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return tunnelFinishedMsg{label: label, err: err}
	})
}

func (m model) openMultiTunnelForSelection() (tea.Model, tea.Cmd) {
	defaultHost := ""
	if item, ok := m.selectedServerItem(); ok {
		if item.kind == serverItemHost {
			defaultHost = m.hosts[item.index].FirstAlias()
		} else {
			defaultHost = m.tunnels[item.index].Host
		}
	}
	m.multiTunnel = newMultiTunnelModal(defaultHost)
	m.mode = modeMultiTunnel
	return m, m.multiTunnel.focusCurrent()
}

func (m model) handleServersShortcut(key string) (tea.Model, tea.Cmd) {
	item, hasItem := m.selectedServerItem()
	switch key {
	case "f":
		if hasItem && item.kind == serverItemTunnel {
			return m.launchTunnelProfile(m.tunnels[item.index])
		}
		return m.openMultiTunnelForSelection()

	case "s":
		if !hasItem {
			return m, nil
		}
		alias := ""
		keyName := ""
		if item.kind == serverItemHost {
			alias = m.hosts[item.index].FirstAlias()
			keyName = m.hosts[item.index].PrimaryKeyName
		} else {
			alias = m.tunnels[item.index].Host
		}
		return m, tea.ExecProcess(sshkeys.SSHConnectHostCmd(alias), func(err error) tea.Msg {
			return sshSessionFinishedMsg{keyName: keyName, label: alias, err: err}
		})

	case "t":
		if !hasItem {
			return m, nil
		}
		alias, hostName, port := "", "", ""
		if item.kind == serverItemHost {
			h := m.hosts[item.index]
			alias, hostName, port = h.FirstAlias(), h.HostName, h.Port
		} else {
			alias = m.tunnels[item.index].Host
			if h, ok := m.findHostByAlias(alias); ok {
				hostName, port = h.HostName, h.Port
			}
		}
		tm, cmd := newTestModalForHost(alias, hostName, port)
		m.testConn = tm
		m.mode = modeTest
		return m, cmd

	case "e":
		if !hasItem || item.kind != serverItemTunnel {
			return m, m.setToast(toastInfo, "Sélectionne un tunnel sauvegardé pour l'éditer (ou [f] pour en créer un)")
		}
		m.multiTunnel = newEditMultiTunnelModal(m.tunnels[item.index])
		m.mode = modeMultiTunnel
		return m, m.multiTunnel.focusCurrent()

	case "d":
		if !hasItem || item.kind != serverItemTunnel {
			return m, m.setToast(toastInfo, "Seuls les tunnels de l'historique peuvent être supprimés ici")
		}
		m.deleteYes = false
		m.mode = modeDeleteTunnel
		return m, nil
	}
	return m, nil
}

func directShortcutAction(tab activeTab, key string) keyActionID {
	if tab == tabKeys {
		switch key {
		case "s":
			return actionSSH
		case "f":
			return actionTunnel
		case "t":
			return actionTest
		case "u":
			return actionDeploy
		case "h":
			return actionAddHost
		case "c":
			return actionCopy
		case "g":
			return actionRegenPub
		case "a":
			return actionAgent
		case "m":
			return actionChangePass
		case "p":
			return actionFixPerms
		case "d":
			return actionDelete
		}
		return actionNone
	}

	switch key {
	case "s":
		return actionHostSSH
	case "f":
		return actionHostTunnel
	case "t":
		return actionHostTest
	case "e":
		return actionHostEdit
	case "x":
		return actionHostPurgeKnown
	case "g":
		return actionHostJumpKey
	case "d":
		return actionHostDelete
	}
	return actionNone
}

func (m *model) moveCursor(delta int) {
	switch m.tab {
	case tabKeys:
		if next := m.keyCursor + delta; next >= 0 && next < len(m.filteredKeys) {
			m.keyCursor = next
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
	case tabHosts:
		if next := m.hostCursor + delta; next >= 0 && next < len(m.filteredHosts) {
			m.hostCursor = next
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
	case tabServers:
		if next := m.serverCursor + delta; next >= 0 && next < len(m.serverItems) {
			m.serverCursor = next
			m.ensureCursorVisible()
			m.syncDetailViewport(true)
		}
	}
}

func (m *model) jumpCursor(idx int) {
	switch m.tab {
	case tabKeys:
		m.keyCursor = idx
	case tabHosts:
		m.hostCursor = idx
	case tabServers:
		m.serverCursor = idx
	}
	m.ensureCursorVisible()
	m.syncDetailViewport(true)
}

func (m *model) jumpCursorEnd() {
	switch m.tab {
	case tabKeys:
		if len(m.filteredKeys) > 0 {
			m.jumpCursor(len(m.filteredKeys) - 1)
		}
	case tabHosts:
		if len(m.filteredHosts) > 0 {
			m.jumpCursor(len(m.filteredHosts) - 1)
		}
	case tabServers:
		if len(m.serverItems) > 0 {
			m.jumpCursor(len(m.serverItems) - 1)
		}
	}
}

func (m model) openCurrentPalette() (tea.Model, tea.Cmd) {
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
}

func (m model) executeAction(act keyActionID) (tea.Model, tea.Cmd) {
	switch act {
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
		return m, tea.ExecProcess(sshkeys.ChangePassphraseCmd(k.PrivPath), func(err error) tea.Msg {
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
		return m.toggleSelectedKeyAgent()

	case actionDelete:
		if _, ok := m.selectedKey(); !ok {
			return m, nil
		}
		m.deleteYes = false
		m.mode = modeDelete
		return m, nil

	case actionHostSSH:
		h, ok := m.selectedHost()
		if !ok || h.IsWildcard {
			return m, m.setToast(toastError, "Impossible de se connecter à un bloc wildcard (*)")
		}
		alias := h.FirstAlias()
		return m, tea.ExecProcess(sshkeys.SSHConnectHostCmd(alias), func(err error) tea.Msg {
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
		tm, cmd := newTestModalForHost(h.FirstAlias(), h.HostName, h.Port)
		m.testConn = tm
		m.mode = modeTest
		return m, cmd

	case actionHostEdit:
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		if h.IsWildcard {
			return m, m.setToast(toastError, "Édition simplifiée non disponible sur un bloc wildcard (*)")
		}
		if !h.InMainConfig {
			return m, m.setToast(toastError, "Cet hôte vient d'un fichier Include (édition réservée à ~/.ssh/config)")
		}
		m.addHost = newEditHostModal(h, m.sshDir)
		m.mode = modeAddHost
		return m, m.addHost.focusCurrent()

	case actionHostPurgeKnown:
		h, ok := m.selectedHost()
		if !ok || h.IsWildcard {
			return m, m.setToast(toastError, "Purge known_hosts impossible sur un bloc wildcard (*)")
		}
		targets := []string{h.FirstAlias()}
		if h.HostName != "" {
			targets = append(targets, h.HostName)
		}
		removed, err := sshkeys.PurgeKnownHost(targets, h.Port)
		if err != nil {
			return m, m.setToast(toastError, err.Error())
		}
		if removed == 0 {
			return m, m.setToast(toastInfo, fmt.Sprintf("Aucune entrée pour %s dans ~/.ssh/known_hosts", h.FirstAlias()))
		}
		return m, m.setToast(toastSuccess, fmt.Sprintf("✓ %s purgé de ~/.ssh/known_hosts (%d entrée(s))", h.FirstAlias(), removed))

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

func (m model) toggleSelectedKeyAgent() (tea.Model, tea.Cmd) {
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
	return m, tea.ExecProcess(sshkeys.AddToAgentCmd(k.PrivPath), func(err error) tea.Msg {
		return agentAddFinishedMsg{keyName: k.Name, err: err}
	})
}

func (m model) handleBrowseMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && msg.Y == 0 {
		switch {
		case msg.X >= 10 && msg.X <= 21 && m.tab != tabKeys:
			m.tab = tabKeys
			m.syncDetailViewport(true)
			return m, nil
		case msg.X > 21 && msg.X <= 34 && m.tab != tabHosts:
			m.tab = tabHosts
			m.syncDetailViewport(true)
			return m, nil
		case msg.X > 34 && msg.X <= 50 && m.tab != tabServers:
			m.tab = tabServers
			m.syncDetailViewport(true)
			return m, nil
		}
	}

	g := m.computeLayout()
	inDetailPane := (g.sideBySide && msg.X >= g.detailX) || (!g.sideBySide && msg.Y >= g.detailY)

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if inDetailPane {
			m.detailVP.LineUp(3)
		} else {
			m.moveCursor(-1)
		}
	case tea.MouseButtonWheelDown:
		if inDetailPane {
			m.detailVP.LineDown(3)
		} else {
			m.moveCursor(1)
		}
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress || inDetailPane {
			return m, nil
		}
		row := msg.Y - g.listStartY
		if row >= 0 && row < m.listVisibleRows() {
			switch m.tab {
			case tabKeys:
				if idx := m.keyOffset + row; idx >= 0 && idx < len(m.filteredKeys) && idx != m.keyCursor {
					m.jumpCursor(idx)
				}
			case tabHosts:
				if idx := m.hostOffset + row; idx >= 0 && idx < len(m.filteredHosts) && idx != m.hostCursor {
					m.jumpCursor(idx)
				}
			case tabServers:
				if idx, ok := m.serverRowIndex(row); ok && idx != m.serverCursor {
					m.jumpCursor(idx)
				}
			}
		}
	}
	return m, nil
}

func (m model) updateActions(msg tea.Msg) (tea.Model, tea.Cmd) {
	if isCtrlC(msg) {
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
	if isCtrlC(msg) {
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
	if isCtrlC(msg) {
		return m, tea.Quit
	}

	cmd, cancelled, entry := m.addHost.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if entry != nil {
		var err error
		toastMsg := ""
		if m.addHost.isEditing() {
			err = sshconfig.UpdateHost(m.sshDir, m.addHost.editingOldHost, *entry)
			toastMsg = fmt.Sprintf("✓ Hôte %s mis à jour dans ~/.ssh/config", entry.Host)
		} else {
			err = sshconfig.AddHost(m.sshDir, *entry)
			toastMsg = fmt.Sprintf("✓ Hôte %s ajouté à ~/.ssh/config", entry.Host)
		}
		if err != nil {
			m.addHost.errMsg = err.Error()
			return m, nil
		}
		m.mode = modeBrowse
		return m, tea.Batch(
			loadDataCmd(m.addHost.keyName, entry.Host),
			m.setToast(toastSuccess, toastMsg),
		)
	}
	return m, cmd
}

func (m model) updateDeploy(msg tea.Msg) (tea.Model, tea.Cmd) {
	if isCtrlC(msg) {
		return m, tea.Quit
	}

	cmd, cancelled, launch := m.deploy.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if launch != nil {
		m.mode = modeBrowse
		keyName, label := m.deploy.key.Name, launch.label
		return m, tea.ExecProcess(launch.cmd, func(err error) tea.Msg {
			return deployFinishedMsg{keyName: keyName, label: label, err: err}
		})
	}
	return m, cmd
}

func (m model) updateTest(msg tea.Msg) (tea.Model, tea.Cmd) {
	if isCtrlC(msg) {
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
	if isCtrlC(msg) {
		return m, tea.Quit
	}
	cmd, cancelled, launch := m.connect.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if launch != nil {
		m.mode = modeBrowse
		keyName, label := m.connect.key.Name, launch.label
		return m, tea.ExecProcess(launch.cmd, func(err error) tea.Msg {
			return sshSessionFinishedMsg{keyName: keyName, label: label, err: err}
		})
	}
	return m, cmd
}

func (m model) updateTunnel(msg tea.Msg) (tea.Model, tea.Cmd) {
	if isCtrlC(msg) {
		return m, tea.Quit
	}
	cmd, cancelled, launch := m.tunnel.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if launch != nil {
		m.mode = modeBrowse
		if launch.profile != nil {
			_ = tunnelstore.RecordUsage(m.sshDir, *launch.profile)
		}
		label := launch.label
		return m, tea.ExecProcess(launch.cmd, func(err error) tea.Msg {
			return tunnelFinishedMsg{label: label, err: err}
		})
	}
	return m, cmd
}

func (m model) updateMultiTunnel(msg tea.Msg) (tea.Model, tea.Cmd) {
	if isCtrlC(msg) {
		return m, tea.Quit
	}
	cmd, cancelled, res := m.multiTunnel.update(msg)
	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if res != nil {
		m.mode = modeBrowse
		if !res.launch {
			if err := tunnelstore.Upsert(m.sshDir, res.oldName, res.profile); err != nil {
				return m, m.setToast(toastError, err.Error())
			}
			return m, tea.Batch(
				loadDataCmd("", ""),
				m.setToast(toastSuccess, fmt.Sprintf("✓ Tunnel %s enregistré dans ~/.ssh/gossh.toml", res.profile.Name)),
			)
		}
		return m.launchTunnelProfile(res.profile)
	}
	return m, cmd
}

func (m model) updateDeleteTunnel(msg tea.Msg) (tea.Model, tea.Cmd) {
	item, ok := m.selectedServerItem()
	if !ok || item.kind != serverItemTunnel {
		m.mode = modeBrowse
		return m, nil
	}
	p := m.tunnels[item.index]
	confirmed, done, quit := handleConfirmKeys(msg, &m.deleteYes)
	if quit {
		return m, tea.Quit
	}
	if !done {
		return m, nil
	}
	m.mode = modeBrowse
	if !confirmed {
		return m, nil
	}
	if err := tunnelstore.Delete(m.sshDir, p.Name); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	return m, tea.Batch(
		loadDataCmd("", ""),
		m.setToast(toastSuccess, fmt.Sprintf("✓ Tunnel %s supprimé de ~/.ssh/gossh.toml", p.Name)),
	)
}

func (m model) updateDelete(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := m.selectedKey()
	if !ok {
		m.mode = modeBrowse
		return m, nil
	}
	confirmed, done, quit := handleConfirmKeys(msg, &m.deleteYes)
	if quit {
		return m, tea.Quit
	}
	if !done {
		return m, nil
	}
	m.mode = modeBrowse
	if !confirmed {
		return m, nil
	}
	if err := sshkeys.Delete(k); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	return m, tea.Batch(
		loadDataCmd("", ""),
		m.setToast(toastSuccess, fmt.Sprintf("✓ Clé %s supprimée", k.Name)),
	)
}

func (m model) updateDeleteHost(msg tea.Msg) (tea.Model, tea.Cmd) {
	h, ok := m.selectedHost()
	if !ok {
		m.mode = modeBrowse
		return m, nil
	}
	confirmed, done, quit := handleConfirmKeys(msg, &m.deleteYes)
	if quit {
		return m, tea.Quit
	}
	if !done {
		return m, nil
	}
	m.mode = modeBrowse
	if !confirmed {
		return m, nil
	}
	if err := sshconfig.DeleteHost(m.sshDir, h.Host); err != nil {
		return m, m.setToast(toastError, err.Error())
	}
	return m, tea.Batch(
		loadDataCmd("", ""),
		m.setToast(toastSuccess, fmt.Sprintf("✓ Hôte %s supprimé de ~/.ssh/config", h.Host)),
	)
}

func handleConfirmKeys(msg tea.Msg, selectedYes *bool) (confirmed, done, quit bool) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return false, false, false
	}
	switch keyMsg.String() {
	case "ctrl+c":
		return false, false, true
	case "esc", "n":
		return false, true, false
	case "left", "right", "h", "l", "tab":
		*selectedYes = !*selectedYes
	case "y":
		return true, true, false
	case "enter":
		return *selectedYes, true, false
	}
	return false, false, false
}

func isCtrlC(msg tea.Msg) bool {
	keyMsg, ok := msg.(tea.KeyMsg)
	return ok && keyMsg.String() == "ctrl+c"
}

// serverRowIndex traduit une ligne relative dans la liste Serveurs en index de m.serverItems,
// en tenant compte des en-têtes de sections ("TUNNELS & HISTORIQUE" / "SERVEURS RAPIDES").
func (m model) serverRowIndex(targetRow int) (int, bool) {
	if len(m.serverItems) == 0 || targetRow < 0 {
		return 0, false
	}
	g := m.computeLayout()
	maxRows := max(2, g.leftInnerH-6)
	end := min(len(m.serverItems), m.serverOffset+maxRows)

	curRow := 0
	var lastKind serverItemKind = -1
	for idx := m.serverOffset; idx < end; idx++ {
		item := m.serverItems[idx]
		if item.kind != lastKind {
			if lastKind != -1 {
				curRow++ // ligne vide entre les 2 sections
			}
			curRow++ // titre de section
			lastKind = item.kind
		}
		if curRow == targetRow {
			return idx, true
		}
		curRow++
	}
	return 0, false
}
