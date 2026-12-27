package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	splashDuration  = 2 * time.Second
	splashTickRate  = 80 * time.Millisecond
	splashMaxFrames = int(splashDuration / splashTickRate)
)

type splashTickMsg struct{}

// Grille pixel art 34x28 fidèle à l'icône officielle ChaosGateKeeper
// (bouclier bicolore blanc/orange, arche, 3 nœuds circuit et serrure centrale).
// Légende : '.' transparent, W=#FFFFFF, O=#FC4A00, G=nœud/serrure qui pulse (#FF6E2E)
var cgkIconFrames = [][]string{
	{
		"................WO................",
		"..............WWWOOO..............",
		"............WWWWWOOOOO............",
		".........WWWWWW....OOOOOO.........",
		"......WWOWWWW...WW...OOOOOWW......",
		"...WWWWWWOO....WWWW....OOWWWWWW...",
		"..OWWWWW...OOWW....WWOO...WWWWWO..",
		"..OOW.....WGGG......GGGW.....WOO..",
		"..OO...WWW....WWWOOO....WWW...OO..",
		"..OO..WWW...WWWWWOOOOO...WWW..OO..",
		"..OO...W..OWWWW....OOOWO..W...OO..",
		"..WOO..W.OOWWW......OWWOO.W..OOO..",
		"...WW..W.OWWW........WWWO.W..OO...",
		"..WWWWWW.OWW..........WWO.GGGGWW..",
		"..WWW.WWWOWW...WWOO...WWOGGG.WWW..",
		"...WW.W..WWW..WW..OO..WOO..O.WW...",
		"...WWWW.OOWW..WW..OO..OOOO.OOWW...",
		"...WWW..OOWW...W..O...WWOO..OWW...",
		"....WWO.OOWW...W..O...WWOO.OOO....",
		"....WOOOOOWW...WWOO...WWOOOOOO....",
		".....OOOOOWW..........WWOOOOO.....",
		"......OOOOWW..........WWOOOO......",
		".......OOOWW..........WWOOO.......",
		"........OOWW..........WWOO........",
		"..........WW.W......O.WWW.........",
		"...........W.WWWWOOOO.W...........",
		".............WWWWOOOO.............",
		"...............WWOO...............",
	},
	{
		"................WO................",
		"..............WWWOOO..............",
		"............WWWWWOOOOO............",
		".........WWWWWW....OOOOOO.........",
		"......WWOWWWW...WW...OOOOOWW......",
		"...WWWWWWOO....WWWW....OOWWWWWW...",
		"..OWWWWW...OOWW....WWOO...WWWWWO..",
		"..OOW.....WOOO......OOOW.....WOO..",
		"..OO...WWW....WWWOOO....WWW...OO..",
		"..OO..WWW...WWWWWOOOOO...WWW..OO..",
		"..OO...W..OWWWW....OOOWO..W...OO..",
		"..WOO..W.OOWWW......OWWOO.W..OOO..",
		"...WW..W.OWWW........WWWO.W..OO...",
		"..WWWWWW.OWW..........WWO.OOOOWW..",
		"..WWW.WWWOWW...WWGG...WWOOOO.WWW..",
		"...WW.W..WWW..WW..GG..WOO..O.WW...",
		"...WWWW.OOWW..WW..GG..OOOO.OOWW...",
		"...WWW..OOWW...W..G...WWOO..OWW...",
		"....WWO.OOWW...W..G...WWOO.OOO....",
		"....WOOOOOWW...WWGG...WWOOOOOO....",
		".....OOOOOWW..........WWOOOOO.....",
		"......OOOOWW..........WWOOOO......",
		".......OOOWW..........WWOOO.......",
		"........OOWW..........WWOO........",
		"..........WW.W......O.WWW.........",
		"...........W.WWWWOOOO.W...........",
		".............WWWWOOOO.............",
		"...............WWOO...............",
	},
}

var cgkSpritePalette = map[byte]lipgloss.Color{
	'W': cgkWhite,
	'O': cgkOrange,
	'G': cgkOrangeLight,
}

// Police pixel-art 5x5 pour le titre GOSSH (GO en blanc + SSH en #FC4A00).
var gosshFont = map[rune][5]string{
	'G': {
		" ████",
		"█    ",
		"█  ██",
		"█   █",
		" ████",
	},
	'O': {
		" ███ ",
		"█   █",
		"█   █",
		"█   █",
		" ███ ",
	},
	'S': {
		" ████",
		"█    ",
		" ███ ",
		"    █",
		"████ ",
	},
	'H': {
		"█   █",
		"█   █",
		"█████",
		"█   █",
		"█   █",
	},
}

type splashState struct {
	frame int
}

func splashTickCmd() tea.Cmd {
	return tea.Tick(splashTickRate, func(time.Time) tea.Msg {
		return splashTickMsg{}
	})
}

func (s *splashState) advance() bool {
	s.frame++
	return s.frame >= splashMaxFrames
}

func (s *splashState) progress() float64 {
	if splashMaxFrames <= 0 {
		return 1
	}
	p := float64(s.frame) / float64(splashMaxFrames)
	if p > 1 {
		return 1
	}
	return p
}

// renderPixelSprite rend une grille 2D en demi-blocs Unicode (▀/▄/█) à double résolution verticale.
func renderPixelSprite(grid []string) string {
	var out strings.Builder
	for y := 0; y < len(grid); y += 2 {
		topRow := grid[y]
		botRow := strings.Repeat(".", len(topRow))
		if y+1 < len(grid) {
			botRow = grid[y+1]
		}
		for x := 0; x < len(topRow); x++ {
			tc, hasTop := cgkSpritePalette[topRow[x]]
			bc, hasBot := cgkSpritePalette[botRow[x]]
			switch {
			case hasTop && hasBot:
				if tc == bc {
					out.WriteString(lipgloss.NewStyle().Foreground(tc).Render("█"))
				} else {
					out.WriteString(lipgloss.NewStyle().Foreground(tc).Background(bc).Render("▀"))
				}
			case hasTop:
				out.WriteString(lipgloss.NewStyle().Foreground(tc).Render("▀"))
			case hasBot:
				out.WriteString(lipgloss.NewStyle().Foreground(bc).Render("▄"))
			default:
				out.WriteByte(' ')
			}
		}
		if y+2 < len(grid) {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

// renderGosshTitle affiche "GOSSH" en pixel art : "GO" en blanc pur et "SSH" en #FC4A00 (style ChaosGateKeeper).
func renderGosshTitle() string {
	goLetters := []rune{'G', 'O'}
	sshLetters := []rune{'S', 'S', 'H'}

	whiteStyle := lipgloss.NewStyle().Foreground(colorYellow).Bold(true)
	orangeStyle := lipgloss.NewStyle().Foreground(cgkOrange).Bold(true)

	rows := make([]string, 5)
	for r := 0; r < 5; r++ {
		var goRow, sshRow strings.Builder
		for i, ch := range goLetters {
			if i > 0 {
				goRow.WriteByte(' ')
			}
			goRow.WriteString(gosshFont[ch][r])
		}
		for i, ch := range sshLetters {
			if i > 0 {
				sshRow.WriteByte(' ')
			}
			sshRow.WriteString(gosshFont[ch][r])
		}
		rows[r] = whiteStyle.Render(goRow.String()) + " " + orangeStyle.Render(sshRow.String())
	}
	return strings.Join(rows, "\n")
}

func (s *splashState) view(width, height int) string {
	spriteIdx := (s.frame / 4) % len(cgkIconFrames)
	emblem := renderPixelSprite(cgkIconFrames[spriteIdx])
	title := renderGosshTitle()

	// Barre de progression aux couleurs ChaosGateKeeper (blanc + #FC4A00)
	barW := 30
	filled := int(s.progress() * float64(barW))
	var bar strings.Builder
	for i := 0; i < barW; i++ {
		if i < filled {
			if i == filled-1 {
				bar.WriteString(lipgloss.NewStyle().Foreground(cgkWhite).Render("█"))
			} else {
				bar.WriteString(lipgloss.NewStyle().Foreground(cgkOrange).Render("█"))
			}
		} else {
			bar.WriteString(mutedStyle.Render("░"))
		}
	}

	subtitle := mutedStyle.Render("C H A O S G A T E K E E P E R  ·  D E V S E C O P S")
	skipHint := mutedStyle.Render("Appuie sur une touche pour passer")

	compact := height > 0 && height < 26
	var parts []string
	if compact {
		parts = []string{emblem, title, subtitle, bar.String()}
	} else {
		parts = []string{emblem, "", title, "", subtitle, bar.String(), "", skipHint}
	}

	centered := make([]string, len(parts))
	for i, p := range parts {
		centered[i] = lipgloss.NewStyle().Align(lipgloss.Center).Render(p)
	}
	block := lipgloss.JoinVertical(lipgloss.Center, centered...)

	if width <= 0 || height <= 0 {
		return block
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, block)
}
