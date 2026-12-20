package installer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/filedialog"
	"frthink/internal/install"
	"frthink/internal/kit"
)

// View builds the setup wizard and pumps its install events.
func (in *Installer) View(c *ui.Context) {
	in.Pump()
	if in.Status == StatusRunning || in.events != nil {
		c.AnimationFrame()
	}
	// The setup program shares the application's palette, so the wizard does not
	// look like a different product. The stock theme is replaced before any
	// widget is built.
	theme := *c.Theme()
	design.ApplyTheme(&theme, design.For(&theme))
	c.SetTheme(&theme)
	p := design.For(&theme)
	ui.Column(c).Fill().Background(p.Shell).Children(func() {
		kit.WindowTitleBar(c, kit.TitleBarOptions{
			Icon:             in.Icon,
			Mark:             titleBarMark(in.AppName),
			Title:            in.AppName,
			Subtitle:         "安装程序",
			IsMaximized:      in.IsMaximized,
			OnMinimize:       in.Minimize,
			OnToggleMaximize: in.ToggleMaximize,
			OnClose:          in.requestClose,
		})
		ui.Column(c).FillWidth().Grow(1).Background(p.Paper).
			Padding(design.Space5, design.Space8).Gap(design.Space3).Children(func() {
			ui.Column(c).FillWidth().Gap(design.Space1).Children(func() {
				ui.Text(c, productTitle(in.AppName, in.Version)).FontSize(design.TypeSubtitleSize).
					LineHeight(design.TypeSubtitleLine).FontWeight(600)
				ui.Text(c, in.subtitle()).FontSize(design.TypeSmallSize).
					LineHeight(design.TypeSmallLine).TextColor(p.InkMuted)
			})
			switch in.Status {
			case StatusRunning:
				in.runningStep(c, p)
			case StatusDone:
				in.doneStep(c, p)
			case StatusFailed:
				in.failedStep(c, p)
			default:
				in.welcomeStep(c, p)
			}
		})
	})
	kit.Dialog(c, &in.pickerOpen, func() {
		result := in.picker.View(c)
		switch {
		case result.Closed:
			in.pickerOpen = false
		case result.Accepted:
			in.applyChosenLocation(result.Path)
			in.pickerOpen = false
		}
	})
}

func titleBarMark(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	r, _ := utf8.DecodeRuneInString(trimmed)
	return strings.ToUpper(string(r))
}

func productTitle(name, version string) string {
	if version == "" {
		return name
	}
	return name + " " + version
}

func (in *Installer) subtitle() string {
	switch in.Status {
	case StatusRunning:
		return "正在安装，请稍候。"
	case StatusDone:
		return "安装完成。"
	case StatusFailed:
		return "安装没有完成。"
	}
	return "选择安装位置，然后开始安装。"
}

func (in *Installer) welcomeStep(c *ui.Context, p design.Palette) {
	ui.Column(c).FillWidth().Padding(design.Space4).Gap(design.Space3).
		Background(p.Sheet).Radius(design.RadiusSheet).Border(1, p.Rule.Alpha(0.7)).
		Transition(motionSurface).Children(func() {
		ui.Text(c, "安装位置").FontSize(design.TypeSmallSize).FontWeight(600).TextColor(p.Ink)
		ui.TextInput(c, &in.TargetDir).FillWidth().Height(design.ControlHeightLarge).
			Padding(0, design.Space3).Radius(design.RadiusControl).Background(p.Field).
			Border(1, p.Rule).Transition(motionHover)
		ui.Row(c).FillWidth().Gap(design.Space3).AlignItems(ui.Center).Children(func() {
			if btn := textAction(c, p, "浏览…").Disabled(in.browsing); btn.Clicked() {
				if in.Update != nil {
					in.browsing = true
					go func() {
						path, ok, fallback := pickFolderNative("选择安装位置")
						in.Update(func() {
							in.browsing = false
							switch {
							case ok:
								in.applyChosenLocation(path)
							case fallback:
								in.openFallbackPicker()
							}
						})
					}()
				} else {
					in.openFallbackPicker()
				}
			}
			if textAction(c, p, "恢复默认位置").Clicked() {
				in.cleanupCreatedDir()
				in.TargetDir = in.DefaultDir
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(p.Rule)
		if in.StartMenuDir != "" || in.DesktopDir != "" {
			in.optionRow(c, p, &in.CreateShortcut, "创建桌面和开始菜单快捷方式")
		}
		in.optionRow(c, p, &in.StartWhenDone, "安装完成后启动 "+in.AppName)
	})
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().Gap(design.Space2).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		if quietButton(c, p, "退出安装").Clicked() {
			in.requestClose()
		}
		if primaryButton(c, "安装").Clicked() {
			in.Start()
		}
	})
}

func (in *Installer) optionRow(c *ui.Context, p design.Palette, value *bool, label string) {
	ui.Row(c).Gap(design.Space2).AlignItems(ui.Center).Children(func() {
		kit.Switch(c, value, label)
		ui.Text(c, label).FontSize(design.TypeSmallSize).
			LineHeight(design.TypeSmallLine).TextColor(p.Ink)
	})
}

func (in *Installer) runningStep(c *ui.Context, p design.Palette) {
	ui.Progress(c, in.Progress).FillWidth()
	ui.Column(c).FillWidth().Gap(design.Space1).Children(func() {
		for _, phase := range []install.Phase{
			install.PhasePrepare, install.PhaseWrite, install.PhaseShortcut, install.PhaseRegister,
		} {
			mark := "·"
			color := p.InkTertiary
			switch {
			case phase < in.Phase:
				mark = "✓"
				color = p.Success
			case phase == in.Phase:
				mark = "›"
				color = p.Ink
			}
			ui.Row(c).Gap(design.Space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, mark).FontSize(design.TypeSmallSize).TextColor(color).Width(12)
				ui.Text(c, install.PhaseLabel(phase)).FontSize(design.TypeSmallSize).
					LineHeight(design.TypeSmallLine).TextColor(color)
			})
		}
	})
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
		if quietButton(c, p, "取消安装").Clicked() {
			in.Quit()
			in.Status = StatusWelcome
		}
	})
}

func (in *Installer) doneStep(c *ui.Context, p design.Palette) {
	willLaunch := in.StartWhenDone && in.Launch != nil
	ui.Text(c, "程序已安装到 "+in.TargetDir).FontSize(design.TypeSmallSize).
		LineHeight(design.TypeBodyLine).TextColor(p.InkMuted).MaxLines(2)
	if willLaunch {
		ui.Text(c, "点击“完成并启动”打开 "+in.AppName+"。").
			FontSize(design.TypeSmallSize).LineHeight(design.TypeSmallLine).TextColor(p.InkMuted)
	} else {
		ui.Text(c, "点击“完成”关闭安装程序。").
			FontSize(design.TypeSmallSize).LineHeight(design.TypeSmallLine).TextColor(p.InkMuted)
	}
	if in.LaunchErr != "" {
		ui.Text(c, in.LaunchErr).FontSize(design.TypeSmallSize).
			LineHeight(design.TypeSmallLine).TextColor(p.Danger).MaxLines(2)
	}
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().Gap(design.Space2).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		if in.LaunchErr != "" {
			if quietButton(c, p, "关闭").Clicked() {
				in.requestClose()
			}
		}
		label := "完成"
		if willLaunch {
			label = "完成并启动"
			if in.LaunchErr != "" {
				label = "重试启动"
			}
		}
		if primaryButton(c, label).Clicked() {
			in.finish()
		}
	})
}

func (in *Installer) failedStep(c *ui.Context, p design.Palette) {
	ui.Text(c, in.Err).FontSize(design.TypeSmallSize).LineHeight(design.TypeBodyLine).TextColor(p.Danger)
	ui.Text(c, "可以修改安装位置后重试；已经写入的文件会留在原处。").
		FontSize(design.TypeCaptionSize).LineHeight(design.TypeCaptionLine).TextColor(p.InkTertiary)
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().Gap(design.Space2).Justify(ui.End).Children(func() {
		if quietButton(c, p, "返回").Clicked() {
			in.Status = StatusWelcome
			in.Err = ""
		}
		if primaryButton(c, "重试").Clicked() {
			in.Start()
		}
	})
}

func primaryButton(c *ui.Context, label string) ui.Element {
	button := ui.PrimaryButton(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightLarge).
		Padding(0, design.Space4).Radius(design.RadiusControl).
		FontSize(design.TypeUISize).FontWeight(600).Transition(motionPress)
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func quietButton(c *ui.Context, p design.Palette, label string) ui.Element {
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightLarge).
		Padding(0, design.Space3).Radius(design.RadiusControl).
		Background(ui.Transparent).Border(1, p.Rule).TextColor(p.Ink).
		FontSize(design.TypeSmallSize).Transition(motionPress)
	if button.Hovered() {
		button.Background(p.Hover)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func textAction(c *ui.Context, p design.Palette, label string) ui.Element {
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightSmall).
		Padding(0, design.Space2).Radius(design.RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).
		TextColor(p.InkMuted).FontSize(design.TypeCaptionSize).Transition(motionPress)
	if button.Hovered() {
		button.Background(p.Hover).TextColor(p.Accent)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func installerPlaces(defaultDir string) []filedialog.Place {
	var places []filedialog.Place
	seen := map[string]bool{}
	add := func(label, path string) {
		if path == "" || seen[path] {
			return
		}
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			return
		}
		seen[path] = true
		places = append(places, filedialog.Place{Label: label, Path: path})
	}
	if home, err := os.UserHomeDir(); err == nil {
		add("主目录", home)
		add("桌面", filepath.Join(home, "Desktop"))
	}
	if defaultDir != "" {
		add("默认上级", filepath.Dir(defaultDir))
	}
	if runtime.GOOS == "windows" {
		for drive := byte('C'); drive <= 'Z'; drive++ {
			root := string(drive) + `:\`
			add(string(drive)+": 盘", root)
		}
	} else {
		add("根目录", "/")
	}
	return places
}
