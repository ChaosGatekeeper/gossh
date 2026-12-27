package tui

import "github.com/charmbracelet/lipgloss"

// Palette inspirée de Mistral AI (dégradé flamme jaune -> ambre -> orange -> vermillon + tons chauds)
var (
	mistralYellow    = lipgloss.Color("#FFD800")
	mistralAmber     = lipgloss.Color("#FFAF00")
	mistralOrange    = lipgloss.Color("#FF8205")
	mistralFlame     = lipgloss.Color("#FA500F")
	mistralVermilion = lipgloss.Color("#E10500")

	colorPrimary   = lipgloss.AdaptiveColor{Light: "#EA580C", Dark: "#FF8205"}
	colorFlame     = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#FA500F"}
	colorAmber     = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FFAF00"}
	colorYellow    = lipgloss.AdaptiveColor{Light: "#A16207", Dark: "#FFD800"}
	colorSuccess   = lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"}
	colorWarning   = lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FFAF00"}
	colorDanger    = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"}
	colorMuted     = lipgloss.AdaptiveColor{Light: "#78716C", Dark: "#A8A29E"}
	colorBorder    = lipgloss.AdaptiveColor{Light: "#D6D3D1", Dark: "#44403C"}
	colorHighlight = lipgloss.AdaptiveColor{Light: "#FFEDD5", Dark: "#292524"}
	colorText      = lipgloss.AdaptiveColor{Light: "#1C1917", Dark: "#FAFAF9"}

	appTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#1C1917")).
			Background(mistralOrange).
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
				Foreground(colorAmber)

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
			Foreground(colorAmber)

	modalStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorFlame).
			Padding(1, 2)

	dangerModalStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(mistralVermilion).
				Padding(1, 2)

	activeButtonStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#1C1917")).
				Background(mistralOrange).
				Padding(0, 2)

	dangerButtonStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#FFFFFF")).
				Background(mistralVermilion).
				Padding(0, 2)

	inactiveButtonStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 2)

	shortcutBadgeStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorFlame)

	activeTabStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#1C1917")).
			Background(mistralAmber).
			Padding(0, 1)

	inactiveTabStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 1)
)

// renderMistralBrand affiche la barre signature dégradée Mistral + le badge gossh.
func renderMistralBrand() string {
	stripes := lipgloss.NewStyle().Foreground(mistralYellow).Render("▌") +
		lipgloss.NewStyle().Foreground(mistralAmber).Render("▌") +
		lipgloss.NewStyle().Foreground(mistralOrange).Render("▌") +
		lipgloss.NewStyle().Foreground(mistralFlame).Render("▌") +
		lipgloss.NewStyle().Foreground(mistralVermilion).Render("▌")
	return stripes + " " + appTitleStyle.Render(" GOSSH ")
}
