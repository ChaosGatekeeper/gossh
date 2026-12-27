package tui

import "github.com/charmbracelet/lipgloss"

// Palette exacte de ChaosGateKeeper (extraite du logo officiel : #FC4A00 + #FFFFFF + gris sombres neutres).
var (
	cgkOrange      = lipgloss.Color("#FC4A00")
	cgkOrangeLight = lipgloss.Color("#FF6E2E")
	cgkOrangeGlow  = lipgloss.Color("#FF9259")
	cgkWhite       = lipgloss.Color("#FFFFFF")
	cgkRed         = lipgloss.Color("#EF4444")

	colorPrimary   = lipgloss.AdaptiveColor{Light: "#E04000", Dark: "#FC4A00"}
	colorFlame     = lipgloss.AdaptiveColor{Light: "#C83700", Dark: "#FF6E2E"}
	colorAmber     = lipgloss.AdaptiveColor{Light: "#D95300", Dark: "#FF9259"}
	colorYellow    = lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#FFFFFF"}
	colorSuccess   = lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"}
	colorWarning   = lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"}
	colorDanger    = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"}
	colorMuted     = lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#A1A1AA"}
	colorBorder    = lipgloss.AdaptiveColor{Light: "#D4D4D8", Dark: "#3F3F46"}
	colorHighlight = lipgloss.AdaptiveColor{Light: "#FFEDE5", Dark: "#27272A"}
	colorText      = lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#FAFAFA"}

	appTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cgkWhite).
			Background(cgkOrange).
			Padding(0, 1)

	headerMetaStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	headerBadgeGreen = lipgloss.NewStyle().
				Foreground(colorSuccess).
				Bold(true)

	paneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	activePaneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(0, 1)

	sectionTitleStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorPrimary)

	selectedItemStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorYellow).
				Background(colorHighlight)

	normalItemStyle = lipgloss.NewStyle().
			Foreground(colorText)

	mutedStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	keyTypeBadgeStyle = lipgloss.NewStyle().
				Foreground(colorAmber)

	successStyle = lipgloss.NewStyle().
			Foreground(colorSuccess).
			Bold(true)

	warningStyle = lipgloss.NewStyle().
			Foreground(colorWarning).
			Bold(true)

	dangerStyle = lipgloss.NewStyle().
			Foreground(colorDanger).
			Bold(true)

	labelStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorMuted).
			Width(13)

	fingerprintStyle = lipgloss.NewStyle().
				Foreground(colorFlame)

	hostNameStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)

	pubKeyBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Foreground(colorMuted).
			Padding(0, 1)

	helpKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)

	helpDescStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	toastSuccessStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorSuccess)

	toastErrorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDanger)

	toastInfoStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorFlame)

	modalStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 2)

	dangerModalStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(cgkRed).
				Padding(1, 2)

	activeButtonStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(cgkWhite).
				Background(cgkOrange).
				Padding(0, 2)

	dangerButtonStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(cgkWhite).
				Background(cgkRed).
				Padding(0, 2)

	inactiveButtonStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 2)

	shortcutBadgeStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorPrimary)

	activeTabStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cgkWhite).
			Background(cgkOrange).
			Padding(0, 1)

	inactiveTabStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 1)
)

// renderBrand affiche le badge GOSSH dans le style bicolore ChaosGateKeeper (GO blanc + SSH #FC4A00).
func renderBrand() string {
	mark := lipgloss.NewStyle().Foreground(colorYellow).Render("▌") +
		lipgloss.NewStyle().Foreground(cgkOrange).Render("▌")
	goPart := lipgloss.NewStyle().Bold(true).Foreground(colorYellow).Render("GO")
	sshPart := lipgloss.NewStyle().Bold(true).Foreground(cgkOrange).Render("SSH")
	return mark + " " + goPart + sshPart
}
