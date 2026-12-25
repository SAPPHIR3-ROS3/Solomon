package termcolor

import (
	"github.com/charmbracelet/lipgloss"
)

const (
	colorUser              = "#00FFFF"
	colorAssistant         = "#00FF00"
	colorTool              = "#FFF69D"
	colorThinking          = "#808080"
	colorWhite             = "#FFFFFF"
	colorContext           = "#5555FF"
	colorSystem            = "#AA55FF"
	colorRed               = "#FF5555"
	colorGold              = "#FFD700"
	colorImgBG             = "#00D1F0"
	colorAtTagBG           = "#B8860B"
	colorEditFileOldBG     = "#5c0000"
	colorEditFileNewBG     = "#005c00"
	colorOrchestrateCodeFG = "#006400"
	colorGoKeyword         = "#569CD6"
	colorGoString          = "#FF79C6"
	colorGoComment         = "#6A9955"
	colorGoFunction        = "#DCDCAA"
	colorGoNumber          = "#B5CEA8"
	colorGoPlain           = "#D4D4D4"
	colorGoParen0          = "#FFD700"
	colorGoParen1          = "#FF55FF"
	colorGoParen2          = "#5555FF"
)

var dark struct {
	user            ink
	assistant       ink
	tool            ink
	toolBold        ink
	thinking        ink
	white           ink
	context         ink
	system          ink
	red             ink
	boldGold        ink
	imgTag          ink
	atTag           ink
	editOld         ink
	editNew         ink
	orchestrateCode ink
	goKeyword       ink
	goString        ink
	goComment       ink
	goFunction      ink
	goNumber        ink
	goPlain         ink
	goParen         [3]ink
}

func rebuildTheme() {
	rebuildZshStyles()
	dark.user = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorUser)))
	dark.assistant = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorAssistant)))
	dark.tool = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorTool)))
	dark.toolBold = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorTool)).Bold(true))
	dark.thinking = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorThinking)))
	dark.white = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorWhite)))
	dark.context = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorContext)))
	dark.system = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorSystem)))
	dark.red = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorRed)))
	dark.boldGold = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGold)).Bold(true))
	dark.imgTag = newInk(lipgloss.NewStyle().
		Foreground(lipgloss.Color(colorWhite)).
		Background(lipgloss.Color(colorImgBG)))
	dark.atTag = newInk(lipgloss.NewStyle().
		Foreground(lipgloss.Color(colorWhite)).
		Background(lipgloss.Color(colorAtTagBG)))
	dark.editOld = newInk(lipgloss.NewStyle().
		Foreground(lipgloss.Color(colorWhite)).
		Background(lipgloss.Color(colorEditFileOldBG)))
	dark.editNew = newInk(lipgloss.NewStyle().
		Foreground(lipgloss.Color(colorWhite)).
		Background(lipgloss.Color(colorEditFileNewBG)))
	dark.orchestrateCode = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorOrchestrateCodeFG)).Bold(true))
	dark.goKeyword = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoKeyword)))
	dark.goString = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoString)))
	dark.goComment = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoComment)))
	dark.goFunction = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoFunction)))
	dark.goNumber = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoNumber)))
	dark.goPlain = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoPlain)))
	dark.goParen[0] = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoParen0)))
	dark.goParen[1] = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoParen1)))
	dark.goParen[2] = newInk(lipgloss.NewStyle().Foreground(lipgloss.Color(colorGoParen2)))
}
