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
	paper, sheet, field := ui.Hex(s.paper), ui.Hex(s.sheet), ui.Hex(s.field)
	rule, ink := ui.Hex(s.rule), ui.Hex(s.ink)
	accent, onAccent := ui.Hex(s.accent), ui.Hex(s.onAccent)
	var shellColor ui.Color
	switch {
	case s.shell != "":
		shellColor = ui.Hex(s.shell)
	case s.dark:
		shellColor = paper.Mix(ui.Hex("#000000"), 0.30)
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
		p.Rim = ink.Alpha(0.08)
		return p
	}
	p.ShadowFaint = ui.RGBA(0, 0, 0, 0.03)
	p.ShadowRaised = ui.RGBA(0, 0, 0, 0.06)
	p.ShadowOverlay = ui.RGBA(0, 0, 0, 0.14)
	p.ShadowControl = ui.RGBA(0, 0, 0, 0.10)
	p.Scrim = ui.RGBA(0, 0, 0, 0.35)
	p.Rim = sheet.Mix(ui.Hex("#FFFFFF"), 0.45)
	return p
}

var families = map[ThemeName][2]seeds{
	ThemeCloud: {{
		// Swiss mineral gallery: architectural concrete desk, pure gallery paper, electric cobalt.
		shell: "#E4E8EE",
		paper: "#FAFAFC", sheet: "#FFFFFF", field: "#EDF1F6",
		rule: "#DCE1E8", ink: "#10141A",
		inkMuted: "#535C68", inkTert: "#828B97",
		accent: "#2352E0", accentHover: "#3362EE", accentPressed: "#1B42B8", onAccent: "#FFFFFF",
		danger: "#C0281F", warning: "#9A6A0B", success: "#1C7A4B",
		chartIn: "#2352E0", chartOut: "#2F8F6B", chartContext: "#B4761F",
	}, {
		dark:  true,
		shell: "#080A0D",
		paper: "#111419", sheet: "#191E26", field: "#212731",
		rule: "#28303B", ink: "#F2F5F9",
		inkMuted: "#9AA5B4", inkTert: "#707C8C",
		accent: "#7CA4FF", accentHover: "#92B4FF", accentPressed: "#658FF0", onAccent: "#0A1018",
		danger: "#FF7A70", warning: "#E0B25C", success: "#5FC79C",
		chartIn: "#7CA4FF", chartOut: "#5FC79C", chartContext: "#DFAE6A",
	}},

	ThemeEditorial: {{
		// Roman oat parchment & terracotta vermilion press (default).
		shell: "#E5DAC8",
		paper: "#F5EFE4", sheet: "#FFFDF9", field: "#EAE1D2",
		rule: "#DDD3C2", ink: "#29231E",
		inkMuted: "#665D53", inkTert: "#90867B",
		accent: "#BC441C", accentHover: "#CE5228", accentPressed: "#993513", onAccent: "#FFF9F4",
		danger: "#A3301E", warning: "#8A5A12", success: "#4B6B34",
		chartIn: "#BC441C", chartOut: "#6E7F4A", chartContext: "#C08A3E",
	}, {
		dark:  true,
		shell: "#140F0C",
		paper: "#1E1713", sheet: "#28201A", field: "#312821",
		rule: "#3E332A", ink: "#F5EEE4",
		inkMuted: "#B2A596", inkTert: "#85796C",
		accent: "#EC8554", accentHover: "#F5986B", accentPressed: "#D37041", onAccent: "#1B1108",
		danger: "#F0806A", warning: "#D8AA5E", success: "#8FB56F",
		chartIn: "#EC8554", chartOut: "#8FB56F", chartContext: "#D8AA5E",
	}},

	ThemeBotanical: {{
		// Baize Folio heritage green-baize desk & crisp botanical vellum.
		shell: "#D4E2D7",
		paper: "#F4F8F4", sheet: "#FDFEFB", field: "#E5EFE7",
		rule: "#CEE0D2", ink: "#16241B",
		inkMuted: "#4B6253", inkTert: "#768E7E",
		accent: "#1D6A46", accentHover: "#277D55", accentPressed: "#155436", onAccent: "#F7FBF7",
		danger: "#B03A2E", warning: "#8A6A1E", success: "#1D6A46",
		chartIn: "#1D6A46", chartOut: "#6A8F5A", chartContext: "#C39A45",
	}, {
		dark:  true,
		shell: "#071A13",
		paper: "#0F241C", sheet: "#163026", field: "#1E3B30",
		rule: "#26473A", ink: "#EBF5EE",
		inkMuted: "#9AB8A6", inkTert: "#6E8F7C",
		accent: "#6FD19B", accentHover: "#86DFAD", accentPressed: "#57BA84", onAccent: "#07180F",
		danger: "#F08374", warning: "#D9B35F", success: "#6FD19B",
		chartIn: "#6FD19B", chartOut: "#A5C97F", chartContext: "#D9B35F",
	}},

	ThemeTide: {{
		// Mediterranean coastal sky desk & ocean cerulean ink.
		shell: "#D5E5F0",
		paper: "#F2F8FC", sheet: "#FFFFFF", field: "#E3EEF6",
		rule: "#CCE0EE", ink: "#12212D",
		inkMuted: "#4A5F70", inkTert: "#768C9E",
		accent: "#14668C", accentHover: "#1D79A3", accentPressed: "#0E5272", onAccent: "#F6FCFE",
		danger: "#C0392B", warning: "#9A6A0B", success: "#1B7F6B",
		chartIn: "#14668C", chartOut: "#2E9C8A", chartContext: "#D97742",
	}, {
		dark:  true,
		shell: "#08121C",
		paper: "#101D2B", sheet: "#17283A", field: "#1F3347",
		rule: "#283E54", ink: "#EDF4F9",
		inkMuted: "#96B0C4", inkTert: "#6B869C",
		accent: "#36C6E0", accentHover: "#54D4EB", accentPressed: "#22AFC8", onAccent: "#061920",
		danger: "#F0786A", warning: "#DFAE6A", success: "#5FCBB0",
		chartIn: "#36C6E0", chartOut: "#5FCBB0", chartContext: "#E39A62",
	}},

	ThemePaper: {{
		// Ochre Vellum sunlit butter-ochre desk, cream folio, burnished old-gold.
		shell: "#EAD8AE",
		paper: "#FAF3E0", sheet: "#FFFDF6", field: "#EFE3C6",
		rule: "#DECBA0", ink: "#282216",
		inkMuted: "#635943", inkTert: "#8E8268",
		accent: "#9E5A0D", accentHover: "#B26815", accentPressed: "#804708", onAccent: "#FFFAF0",
		danger: "#B2402C", warning: "#8A5C10", success: "#5C7022",
		chartIn: "#9E5A0D", chartOut: "#6F7A2E", chartContext: "#C08A3E",
	}, {
		dark:  true,
		shell: "#171109",
		paper: "#22190E", sheet: "#2C2113", field: "#362919",
		rule: "#443522", ink: "#F6ECD9",
		inkMuted: "#B8A58A", inkTert: "#8C7A60",
		accent: "#E8A64B", accentHover: "#F2B864", accentPressed: "#CF9036", onAccent: "#1B1105",
		danger: "#ED7F6A", warning: "#D8B05C", success: "#9DBA6C",
		chartIn: "#E8A64B", chartOut: "#9DBA6C", chartContext: "#D8B05C",
	}},

	ThemeCeladon: {{
		// Song-dynasty celadon glaze desk & translucent porcelain paper.
		shell: "#D1E5E3",
		paper: "#F1F8F8", sheet: "#FFFFFF", field: "#E1EFEF",
		rule: "#C7DFDF", ink: "#102428",
		inkMuted: "#476268", inkTert: "#748F95",
		accent: "#147A70", accentHover: "#1C8F84", accentPressed: "#0E635B", onAccent: "#F4FCFB",
		danger: "#B03A33", warning: "#8A6A1E", success: "#2A7F63",
		chartIn: "#147A70", chartOut: "#4E9A8A", chartContext: "#C39A45",
	}, {
		dark:  true,
		shell: "#09171C",
		paper: "#11242B", sheet: "#183039", field: "#203C46",
		rule: "#294954", ink: "#EBF5F7",
		inkMuted: "#9AB9C2", inkTert: "#6E8E98",
		accent: "#46C9B8", accentHover: "#5FD8C8", accentPressed: "#33B2A2", onAccent: "#071A1D",
		danger: "#E2705F", warning: "#D9A85C", success: "#63C0A0",
		chartIn: "#46C9B8", chartOut: "#7CBF8A", chartContext: "#C9A063",
	}},
}

// active is the family the running window draws with, and activePalettes caches
// its precomputed light/dark palettes so per-frame For() calls do zero work.
var (
	active         ThemeName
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
		active = name
		activePalettes = pair
		return
	}
	active = ""
	activePalettes = [2]Palette{cachedLight, cachedDark}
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
