package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorBlurple = lipgloss.Color("#5865F2")
	colorBorder  = lipgloss.Color("#4E5058")
	colorText    = lipgloss.Color("#DCDDDE")
	colorMuted   = lipgloss.Color("#949BA4")
	colorYellow  = lipgloss.Color("#FEE75C")
	colorGreen   = lipgloss.Color("#57F287")
	colorRed     = lipgloss.Color("#ED4245")
	colorCyan    = lipgloss.Color("#00B0F4")
	colorPink    = lipgloss.Color("#EB459E")
	colorWhite   = lipgloss.Color("#FFFFFF")
	colorBG      = lipgloss.Color("#2B2D31")
	colorCodeBG  = lipgloss.Color("#1E1F22")
	colorHighBG  = lipgloss.Color("#3B3F6E")
)

var (
	styleText     = lipgloss.NewStyle().Foreground(colorText)
	styleMuted    = lipgloss.NewStyle().Foreground(colorMuted)
	styleDim      = lipgloss.NewStyle().Foreground(colorMuted).Faint(true)
	styleTitle    = lipgloss.NewStyle().Foreground(colorMuted).Bold(true)
	styleChannel  = lipgloss.NewStyle().Foreground(colorCyan)
	styleSelected = lipgloss.NewStyle().
			Background(colorBlurple).
			Foreground(colorWhite).
			Bold(true)
	styleHighlight = lipgloss.NewStyle().
			Background(colorHighBG).
			Foreground(colorWhite).
			Width(0)
	styleMention = lipgloss.NewStyle().Foreground(colorYellow).Bold(true)
	styleUnread  = lipgloss.NewStyle().Foreground(colorYellow)
	styleError   = lipgloss.NewStyle().Foreground(colorRed)
	styleOK      = lipgloss.NewStyle().Foreground(colorGreen)
	styleLink    = lipgloss.NewStyle().Foreground(colorCyan).Underline(true)
	styleCode    = lipgloss.NewStyle().Foreground(lipgloss.Color("#F2F3F5")).Background(colorCodeBG)
	styleBold    = lipgloss.NewStyle().Bold(true)
	styleItalic  = lipgloss.NewStyle().Italic(true)
	styleStrike  = lipgloss.NewStyle().Strikethrough(true)
	styleUnder   = lipgloss.NewStyle().Underline(true)
)

var authorColors = []lipgloss.Color{
	lipgloss.Color("#EB459E"),
	lipgloss.Color("#00B0F4"),
	lipgloss.Color("#57F287"),
	lipgloss.Color("#FEE75C"),
	lipgloss.Color("#ED4245"),
	lipgloss.Color("#9B59B6"),
	lipgloss.Color("#E67E22"),
	lipgloss.Color("#1ABC9C"),
	lipgloss.Color("#7289DA"),
	lipgloss.Color("#FF73FA"),
}

func borderStyle(focused bool) lipgloss.Style {
	color := colorBorder
	if focused {
		color = colorBlurple
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(color)
}

func authorStyle(id string) lipgloss.Style {
	var h uint32 = 2166136261
	for i := 0; i < len(id); i++ {
		h ^= uint32(id[i])
		h *= 16777619
	}
	return lipgloss.NewStyle().Foreground(authorColors[int(h)%len(authorColors)]).Bold(true)
}
