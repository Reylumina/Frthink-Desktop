package design

import "github.com/egoist/mygo/ui"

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
	paper, sheet, field := ui.Hex(s.paper), ui.Hex(s.sheet), ui.Hex(s.field)
	rule, ink := ui.Hex(s.rule), ui.Hex(s.ink)
	accent, onAccent := ui.Hex(s.accent), ui.Hex(s.onAccent)
	p := Palette{
		// The chrome is the paper a step toward the ink, and the rail is the
		// same surface: nothing in this product floats the navigation.
		Shell:      paper.Mix(ink, 0.03),
		Rail:       paper.Mix(ink, 0.03),
		Paper:      paper,
		Sheet:      sheet,
		Field:      field,
		Hover:      sheet.Mix(ink, 0.05),
		Pressed:    sheet.Mix(ink, 0.09),
		Selected:   sheet.Mix(ink, 0.05).Mix(accent, 0.04),
		Rule:       rule,
		RuleStrong: rule.Mix(ink, 0.14),
		Edge:       rule.Mix(ink, 0.22),

		Ink:         ink,
		InkMuted:    ui.Hex(s.inkMuted),
		InkTertiary: ui.Hex(s.inkTert),

		Accent:        accent,
		AccentHover:   ui.Hex(s.accentHover),
		AccentPressed: ui.Hex(s.accentPressed),
		OnAccent:      onAccent,

		Danger:       ui.Hex(s.danger),
		Warning:      ui.Hex(s.warning),
		Success:      ui.Hex(s.success),
		ChartInput:   ui.Hex(s.chartIn),
		ChartOutput:  ui.Hex(s.chartOut),
		ChartContext: ui.Hex(s.chartContext),

		Selection: accent.Alpha(0.14),
		Focus:     accent.Alpha(0.55),
		Scrollbar: ink.Alpha(0.18),
		Inverse:   ink,
		OnInverse: paper,
	}
	if s.dark {
		p.Rule = ink.Alpha(0.08)
		p.RuleStrong = ink.Alpha(0.14)
		p.Edge = ink.Alpha(0.12)
		p.Scrollbar = paper.Alpha(0.22)
		p.ShadowFaint = ui.RGBA(0, 0, 0, 0.24)
		p.ShadowRaised = ui.RGBA(0, 0, 0, 0.36)
		p.ShadowOverlay = ui.RGBA(0, 0, 0, 0.50)
		p.ShadowControl = ui.RGBA(0, 0, 0, 0.30)
		p.Scrim = ui.RGBA(0, 0, 0, 0.55)
		return p
	}
	p.ShadowFaint = ui.RGBA(0, 0, 0, 0.03)
	p.ShadowRaised = ui.RGBA(0, 0, 0, 0.06)
	p.ShadowOverlay = ui.RGBA(0, 0, 0, 0.14)
	p.ShadowControl = ui.RGBA(0, 0, 0, 0.10)
	p.Scrim = ui.RGBA(0, 0, 0, 0.35)
	return p
}

var families = map[ThemeName][2]seeds{
	ThemeCloud: {{
		// Daylight: a cool grey chrome, white sheets, cobalt for the one action.
		paper: "#FAFBFC", sheet: "#FFFFFF", field: "#F3F5F8",
		rule: "#E3E6EA", ink: "#11161C",
		inkMuted: "#5B6470", inkTert: "#8A929C",
		accent: "#2F5BD7", accentHover: "#3F6BE4", accentPressed: "#2449B4", onAccent: "#FFFFFF",
		danger: "#C0281F", warning: "#9A6A0B", success: "#1C7A4B",
		chartIn: "#2F5BD7", chartOut: "#2F8F6B", chartContext: "#B4761F",
	}, {
		dark:  true,
		paper: "#15181C", sheet: "#1D2126", field: "#232830",
		rule: "#2A3037", ink: "#E9EDF2",
		inkMuted: "#9AA4B0", inkTert: "#737E8A",
		accent: "#7FA1FF", accentHover: "#93B1FF", accentPressed: "#6A8FEF", onAccent: "#0B1119",
		danger: "#FF7A70", warning: "#E0B25C", success: "#5FC79C",
		chartIn: "#7FA1FF", chartOut: "#5FC79C", chartContext: "#DFAE6A",
	}},

	ThemeEditorial: {{
		paper: "#FBF6EE", sheet: "#FFFDF8", field: "#F4EDE2",
		rule: "#E4DACA", ink: "#2A211A",
		inkMuted: "#6B5B4B", inkTert: "#94836F",
		accent: "#B4502F", accentHover: "#C25C38", accentPressed: "#96401F", onAccent: "#FFF8F2",
		danger: "#A3301E", warning: "#8A5A12", success: "#4B6B34",
		chartIn: "#B4502F", chartOut: "#6E7F4A", chartContext: "#C08A3E",
	}, {
		dark:  true,
		paper: "#1B1613", sheet: "#241D18", field: "#2B221C",
		rule: "#33291F", ink: "#F3E9DC",
		inkMuted: "#B3A391", inkTert: "#8A7967",
		accent: "#E08A63", accentHover: "#EB9C78", accentPressed: "#C9764F", onAccent: "#1B1108",
		danger: "#F0806A", warning: "#D8AA5E", success: "#8FB56F",
		chartIn: "#E08A63", chartOut: "#8FB56F", chartContext: "#D8AA5E",
	}},

	ThemeBotanical: {{
		paper: "#F8FAF6", sheet: "#FDFEFA", field: "#F0F4EE",
		rule: "#DFE7DB", ink: "#1F2A22",
		inkMuted: "#5A6B5E", inkTert: "#88998B",
		accent: "#2F6B4F", accentHover: "#387A5A", accentPressed: "#255640", onAccent: "#F7FBF6",
		danger: "#B03A2E", warning: "#8A6A1E", success: "#2F6B4F",
		chartIn: "#2F6B4F", chartOut: "#6A8F5A", chartContext: "#C39A45",
	}, {
		dark:  true,
		paper: "#141A16", sheet: "#1B241E", field: "#212B24",
		rule: "#2A352D", ink: "#E9F1EA",
		inkMuted: "#A2B3A6", inkTert: "#79897D",
		accent: "#7BC49B", accentHover: "#8ED2AC", accentPressed: "#63AE84", onAccent: "#0A150F",
		danger: "#F08374", warning: "#D9B35F", success: "#7BC49B",
		chartIn: "#7BC49B", chartOut: "#A5C97F", chartContext: "#D9B35F",
	}},

	ThemeTide: {{
		paper: "#F7FAFC", sheet: "#FFFFFF", field: "#EFF4F8",
		rule: "#DCE4EC", ink: "#17222D",
		inkMuted: "#55636F", inkTert: "#8394A1",
		accent: "#1E6E8C", accentHover: "#26809F", accentPressed: "#155A75", onAccent: "#F6FBFD",
		danger: "#C0392B", warning: "#9A6A0B", success: "#1B7F6B",
		chartIn: "#1E6E8C", chartOut: "#2E9C8A", chartContext: "#D97742",
	}, {
		dark:  true,
		paper: "#10171D", sheet: "#182128", field: "#1E2932",
		rule: "#28343E", ink: "#E8F1F6",
		inkMuted: "#9AAEB9", inkTert: "#71858F",
		accent: "#6CC3DE", accentHover: "#85D0E7", accentPressed: "#54AECB", onAccent: "#08161C",
		danger: "#F0786A", warning: "#DFAE6A", success: "#5FCBB0",
		chartIn: "#6CC3DE", chartOut: "#5FCBB0", chartContext: "#E39A62",
	}},

	ThemePaper: {{
		paper: "#FDF8F0", sheet: "#FFFBF4", field: "#F5EBDC",
		rule: "#E7D9C4", ink: "#3A2E24",
		inkMuted: "#6E5C4A", inkTert: "#9A8873",
		accent: "#9C5A18", accentHover: "#AE6A28", accentPressed: "#84490F", onAccent: "#FFFAF2",
		danger: "#A93A28", warning: "#8A5C10", success: "#55702F",
		chartIn: "#A9631F", chartOut: "#7A8F4A", chartContext: "#C08A3E",
	}, {
		dark:  true,
		paper: "#1A1510", sheet: "#221B15", field: "#292018",
		rule: "#31261C", ink: "#F2E7D8",
		inkMuted: "#B4A18C", inkTert: "#8B7862",
		accent: "#DFA15C", accentHover: "#EBB072", accentPressed: "#C68C49", onAccent: "#191007",
		danger: "#ED7F6A", warning: "#D8B05C", success: "#9DBA6C",
		chartIn: "#DFA15C", chartOut: "#9DBA6C", chartContext: "#D8B05C",
	}},

	ThemeCeladon: {{
		// The porcelain side of the night desk: same celadon, pale ground.
		paper: "#F7FAFA", sheet: "#FFFFFF", field: "#EFF5F5",
		rule: "#DCE6E6", ink: "#12252A",
		inkMuted: "#4E666D", inkTert: "#7D959B",
		accent: "#1E7F76", accentHover: "#26928A", accentPressed: "#176A62", onAccent: "#F5FCFB",
		danger: "#B03A33", warning: "#8A6A1E", success: "#2A7F63",
		chartIn: "#1E7F76", chartOut: "#4E9A8A", chartContext: "#C39A45",
	}, {
		dark:  true,
		paper: "#16232A", sheet: "#1C2C33", field: "#223038",
		rule: "#2A3B44", ink: "#EAF2F4",
		inkMuted: "#A6B7BD", inkTert: "#7A8D94",
		accent: "#4FB3A6", accentHover: "#5FC4B6", accentPressed: "#3D9488", onAccent: "#08171A",
		danger: "#E2705F", warning: "#D9A85C", success: "#63C0A0",
		chartIn: "#4FB3A6", chartOut: "#7CBF8A", chartContext: "#C9A063",
	}},
}

// active is the family the running window draws with. It is one value for the
// process, set when settings load or change, because MyGo hands every surface a
// Theme and nothing else.
var active ThemeName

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
	if _, ok := families[name]; ok {
		active = name
		return
	}
	active = ""
}

// ActiveTheme returns the family in use.
func ActiveTheme() ThemeName { return active }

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

// PaletteFor returns one family's palette for the given appearance. The neutral
// desk keeps the original Light and Dark tables, so an untouched install looks
// exactly as it did.
func PaletteFor(name ThemeName, dark bool) Palette {
	seeds, ok := families[name]
	if !ok {
		if dark {
			return Dark()
		}
		return Light()
	}
	if dark {
		return seeds[1].palette()
	}
	return seeds[0].palette()
}
