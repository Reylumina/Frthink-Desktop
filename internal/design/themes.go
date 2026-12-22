package design

import "github.com/egoist/mygo/style"

// A theme family is one palette built from fourteen seeds. Everything else in
// Palette is derived, so a family states what makes it itself — its paper, its
// ink, its one signal color — and cannot drift from the rest of the product by
// inventing its own hover fill or shadow value.
//
// The families are the six desks the product ships: a neutral cloud, a warm
// editorial paper, a sage morning, a coastal sky, a tactile cream and a night
// celadon. The zero name is the original neutral desk, which is what an archive
// saved before the families existed resolves to.

// ThemeName selects a palette family.
type ThemeName string

const (
	// ThemeCloud is 云舞净白: a cool neutral canvas with a cobalt signal.
	ThemeCloud ThemeName = "cloud"
	// ThemeEditorial is 暖陶纸感: warm paper with terracotta.
	ThemeEditorial ThemeName = "editorial"
	// ThemeBotanical is 柔雾晨绿: sage surfaces with evergreen.
	ThemeBotanical ThemeName = "botanical"
	// ThemeTide is 晴空潮汐: pale blue-white with an ocean accent.
	ThemeTide ThemeName = "tide"
	// ThemePaper is 触觉暖杏: cream stock with a caramel accent.
	ThemePaper ThemeName = "paper"
	// ThemeCeladon is 月影青瓷: a deep night desk with celadon.
	ThemeCeladon ThemeName = "celadon"
)

// seeds are the colors a family states. The rest of Palette is derived from
// them, which keeps one family's hover state from being three shades off
// another's.
type seeds struct {
	shell               string
	paper, sheet, field string
	rule, ink           string
	inkMuted, inkTert   string
	accent, accentHover string
	accentPressed       string
	onAccent            string
	danger, warning     string
	success             string
	chartIn, chartOut   string
	chartContext        string
	dark                bool
}

func (s seeds) palette() Palette {
	paper, sheet, field := style.Hex(s.paper), style.Hex(s.sheet), style.Hex(s.field)
	rule, ink := style.Hex(s.rule), style.Hex(s.ink)
	accent, onAccent := style.Hex(s.accent), style.Hex(s.onAccent)
	var shellColor style.Color
	switch {
	case s.shell != "":
		shellColor = style.Hex(s.shell)
	case s.dark:
		shellColor = paper.Mix(style.Hex("#000000"), 0.30)
	default:
		shellColor = paper.Mix(ink, 0.055)
	}
	p := Palette{
		// The chrome is the physical studio desk behind the floating folio sheet:
		// clearly deeper than the paper so the workspace reads as an uncut folio.
		Shell:      shellColor,
		Rail:       shellColor,
		Paper:      paper,
		Sheet:      sheet,
		Field:      field.Mix(ink, 0.02),
		Hover:      sheet.Mix(ink, 0.06),
		Pressed:    sheet.Mix(ink, 0.10),
		Selected:   sheet.Mix(ink, 0.05).Mix(accent, 0.05),
		Rule:       rule,
		RuleStrong: rule.Mix(ink, 0.14),
		Edge:       rule.Mix(ink, 0.22),
		RuleFaint:  rule.Alpha(0.55),
		RuleSubtle: rule.Alpha(0.65),
		RuleMid:    rule.Alpha(0.75),

		Ink:                ink,
		InkMuted:           style.Hex(s.inkMuted),
		InkTertiary:        style.Hex(s.inkTert),
		FieldBorder:        ink.Alpha(0.10),
		FieldHover:         ink.Alpha(0.18),
		ControlHoverBorder: ink.Alpha(0.16),
		FocusHalo:          accent.Alpha(0.10),
		Tick:               style.Hex(s.inkMuted).Alpha(0.45),
		DangerSurface:      style.Hex(s.danger).Alpha(0.06),
		DangerBorder:       style.Hex(s.danger).Alpha(0.32),
		DangerHover:        style.Hex(s.danger).Alpha(0.10),

		Accent:        accent,
		AccentHover:   style.Hex(s.accentHover),
		AccentPressed: style.Hex(s.accentPressed),
		OnAccent:      onAccent,

		Danger:       style.Hex(s.danger),
		Warning:      style.Hex(s.warning),
		Success:      style.Hex(s.success),
		ChartInput:   style.Hex(s.chartIn),
		ChartOutput:  style.Hex(s.chartOut),
		ChartContext: style.Hex(s.chartContext),

		Selection: accent.Alpha(0.14),
		Focus:     accent.Alpha(0.55),
		Scrollbar: ink.Alpha(0.18),
		Inverse:   ink,
		OnInverse: paper,
	}
	if s.dark {
		// Keep each theme's tinted rule/edge instead of replacing them with neutral
		// white alphas, and keep Field recessed below Paper (Shell < Field < Paper < Sheet)
		// so the physical desk -> folio -> raised card -> recessed well hierarchy
		// matches light mode.
		p.Field = paper.Mix(shellColor, 0.65)
		p.Scrollbar = ink.Alpha(0.16)
		p.ShadowFaint = style.RGBA(0, 0, 0, 0.24)
		p.ShadowRaised = style.RGBA(0, 0, 0, 0.36)
		p.ShadowOverlay = style.RGBA(0, 0, 0, 0.50)
		p.ShadowControl = style.RGBA(0, 0, 0, 0.30)
		p.Scrim = style.RGBA(0, 0, 0, 0.55)
		return p
	}
	p.ShadowFaint = style.RGBA(0, 0, 0, 0.03)
	p.ShadowRaised = style.RGBA(0, 0, 0, 0.06)
	p.ShadowOverlay = style.RGBA(0, 0, 0, 0.14)
	p.ShadowControl = style.RGBA(0, 0, 0, 0.10)
	p.Scrim = style.RGBA(0, 0, 0, 0.35)
	return p
}

var families = map[ThemeName][2]seeds{
	ThemeCloud: {{
		// Swiss mineral gallery: architectural concrete desk, pure gallery paper, electric cobalt.
		shell: "#E9EDF3",
		paper: "#FAFAFC", sheet: "#FFFFFF", field: "#EFF2F6",
		rule: "#DFE4EB", ink: "#10141A",
		inkMuted: "#4B5460", inkTert: "#636D7A",
		accent: "#2352E0", accentHover: "#3362EE", accentPressed: "#1B42B8", onAccent: "#FFFFFF",
		danger: "#C0281F", warning: "#9A6A0B", success: "#1C7A4B",
		chartIn: "#2A78D6", chartOut: "#D45B2A", chartContext: "#138F63",
	}, {
		dark:  true,
		shell: "#13161C",
		paper: "#1B1F27", sheet: "#252B36", field: "#151820",
		rule: "#2F3643", ink: "#F2F5F9",
		inkMuted: "#A8B2C2", inkTert: "#8A95A8",
		accent: "#7DA4F7", accentHover: "#92B4FA", accentPressed: "#6790E8", onAccent: "#0A1018",
		danger: "#E06B62", warning: "#D4A652", success: "#4EB589",
		chartIn: "#3987E5", chartOut: "#D95926", chartContext: "#199E70",
	}},

	ThemeEditorial: {{
		// Roman oat parchment & terracotta vermilion press (default).
		shell: "#EBE4D8",
		paper: "#F6F1E8", sheet: "#FFFDF9", field: "#EDE6DA",
		rule: "#E1D8C9", ink: "#29231E",
		inkMuted: "#5C5349", inkTert: "#6E6459",
		accent: "#BC441C", accentHover: "#CE5228", accentPressed: "#993513", onAccent: "#FFF9F4",
		danger: "#A3301E", warning: "#8A5A12", success: "#4B6B34",
		chartIn: "#2A78D6", chartOut: "#D45B2A", chartContext: "#138F63",
	}, {
		dark:  true,
		shell: "#151311",
		paper: "#1F1C19", sheet: "#2B2622", field: "#181513",
		rule: "#38322C", ink: "#F4EFEA",
		inkMuted: "#B8AFA4", inkTert: "#998F84",
		accent: "#E37B54", accentHover: "#EE8E6A", accentPressed: "#CE6842", onAccent: "#1B1108",
		danger: "#D96E5B", warning: "#CC9C52", success: "#7FA660",
		chartIn: "#3987E5", chartOut: "#D95926", chartContext: "#199E70",
	}},

	ThemeBotanical: {{
		// Baize Folio heritage green-baize desk & crisp botanical vellum.
		shell: "#E0EAE2",
		paper: "#F5F8F5", sheet: "#FDFEFB", field: "#E8EFE9",
		rule: "#D5E2D7", ink: "#16241B",
		inkMuted: "#43584B", inkTert: "#566E5E",
		accent: "#1D6A46", accentHover: "#277D55", accentPressed: "#155436", onAccent: "#F7FBF7",
		danger: "#B03A2E", warning: "#8A6A1E", success: "#1D6A46",
		chartIn: "#2A78D6", chartOut: "#D45B2A", chartContext: "#138F63",
	}, {
		dark:  true,
		shell: "#121715",
		paper: "#1A201D", sheet: "#242D29", field: "#141917",
		rule: "#2E3A34", ink: "#EFF4F1",
		inkMuted: "#A4B6AD", inkTert: "#869B91",
		accent: "#64C795", accentHover: "#79D3A6", accentPressed: "#50B281", onAccent: "#07180F",
		danger: "#DC7264", warning: "#CCA352", success: "#5CC08A",
		chartIn: "#3987E5", chartOut: "#D95926", chartContext: "#199E70",
	}},

	ThemeTide: {{
		// Mediterranean coastal sky desk & ocean cerulean ink.
		shell: "#E0EBF2",
		paper: "#F3F8FC", sheet: "#FFFFFF", field: "#E7EFF5",
		rule: "#D3E2EE", ink: "#12212D",
		inkMuted: "#425666", inkTert: "#556C7E",
		accent: "#14668C", accentHover: "#1D79A3", accentPressed: "#0E5272", onAccent: "#F6FCFE",
		danger: "#C0392B", warning: "#9A6A0B", success: "#1B7F6B",
		chartIn: "#2A78D6", chartOut: "#D45B2A", chartContext: "#138F63",
	}, {
		dark:  true,
		shell: "#12161C",
		paper: "#1A2029", sheet: "#242D39", field: "#141920",
		rule: "#2E3947", ink: "#EEF3F8",
		inkMuted: "#A3B3C4", inkTert: "#8697AA",
		accent: "#5ABEDB", accentHover: "#72CBE5", accentPressed: "#46A8C5", onAccent: "#061920",
		danger: "#DE6D60", warning: "#D2A05C", success: "#4EB89E",
		chartIn: "#3987E5", chartOut: "#D95926", chartContext: "#199E70",
	}},

	ThemePaper: {{
		// Ochre Vellum sunlit butter-ochre desk, cream folio, burnished old-gold.
		shell: "#ECE5D7",
		paper: "#FAF6EC", sheet: "#FFFDF8", field: "#F0EADF",
		rule: "#E2DAC8", ink: "#282216",
		inkMuted: "#594F3B", inkTert: "#6B604A",
		accent: "#9E5A0D", accentHover: "#B26815", accentPressed: "#804708", onAccent: "#FFFAF0",
		danger: "#B2402C", warning: "#8A5C10", success: "#5C7022",
		chartIn: "#2A78D6", chartOut: "#D45B2A", chartContext: "#138F63",
	}, {
		dark:  true,
		shell: "#161310",
		paper: "#201D18", sheet: "#2C2721", field: "#181511",
		rule: "#3A342C", ink: "#F4EFE6",
		inkMuted: "#BBB0A1", inkTert: "#9D9182",
		accent: "#DFB060", accentHover: "#EABF76", accentPressed: "#C89A4B", onAccent: "#1B1105",
		danger: "#DC705C", warning: "#CC9F4E", success: "#8CAB5E",
		chartIn: "#3987E5", chartOut: "#D95926", chartContext: "#199E70",
	}},

	ThemeCeladon: {{
		// Song-dynasty celadon glaze desk & translucent porcelain paper.
		shell: "#DEECEB",
		paper: "#F2F8F8", sheet: "#FFFFFF", field: "#E5EFEF",
		rule: "#CFE2E2", ink: "#102428",
		inkMuted: "#3F585E", inkTert: "#536E74",
		accent: "#147A70", accentHover: "#1C8F84", accentPressed: "#0E635B", onAccent: "#F4FCFB",
		danger: "#B03A33", warning: "#8A6A1E", success: "#2A7F63",
		chartIn: "#2A78D6", chartOut: "#D45B2A", chartContext: "#138F63",
	}, {
		dark:  true,
		shell: "#121618",
		paper: "#1A2022", sheet: "#242D30", field: "#14191B",
		rule: "#2E393D", ink: "#EFF4F5",
		inkMuted: "#A4B6BA", inkTert: "#869A9F",
		accent: "#5AC5B7", accentHover: "#72D2C5", accentPressed: "#46B0A2", onAccent: "#071A1D",
		danger: "#D96A5A", warning: "#CC9B52", success: "#52B392",
		chartIn: "#3987E5", chartOut: "#D95926", chartContext: "#199E70",
	}},
}

// activePalettes caches the running family's precomputed light/dark palettes
// so per-frame For() calls do zero work.
var (
	cachedLight    Palette
	cachedDark     Palette
	cachedPalettes map[ThemeName][2]Palette
	activePalettes [2]Palette
)

func init() {
	cachedLight = Light()
	cachedDark = Dark()
	cachedPalettes = make(map[ThemeName][2]Palette, len(families))
	for name, pair := range families {
		cachedPalettes[name] = [2]Palette{pair[0].palette(), pair[1].palette()}
	}
	activePalettes = [2]Palette{cachedLight, cachedDark}
}

// KnownTheme reports whether name is one of the six palette families. A
// settings document that names none of them resolves to the first desk, so the
// picker always has a selection to show.
func KnownTheme(name string) bool {
	_, ok := families[ThemeName(name)]
	return ok
}

// SetActiveTheme selects the family. An unknown name falls back to the neutral
// desk, so a settings file from a newer build never leaves the window unstyled.
func SetActiveTheme(name ThemeName) {
	if pair, ok := cachedPalettes[name]; ok {
		activePalettes = pair
		return
	}
	activePalettes = [2]Palette{cachedLight, cachedDark}
}

// ThemeNames lists the families in the order a picker shows them.
func ThemeNames() []ThemeName {
	return []ThemeName{ThemeCloud, ThemeEditorial, ThemeBotanical, ThemeTide, ThemePaper, ThemeCeladon}
}

// ThemeLabel is the family's name as the interface writes it.
func ThemeLabel(name ThemeName) string {
	switch name {
	case ThemeCloud:
		return "云舞净白"
	case ThemeEditorial:
		return "暖陶纸感"
	case ThemeBotanical:
		return "柔雾晨绿"
	case ThemeTide:
		return "晴空潮汐"
	case ThemePaper:
		return "触觉暖杏"
	case ThemeCeladon:
		return "月影青瓷"
	default:
		return "中性"
	}
}

// PaletteFor returns one family's precomputed palette for the given appearance.
func PaletteFor(name ThemeName, dark bool) Palette {
	pair, ok := cachedPalettes[name]
	if !ok {
		if dark {
			return cachedDark
		}
		return cachedLight
	}
	if dark {
		return pair[1]
	}
	return pair[0]
}
