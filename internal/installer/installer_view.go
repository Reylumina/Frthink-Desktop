package installer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/filedialog"
	"frthink/internal/install"
	"frthink/internal/kit"
)

// View builds the setup wizard. The install channel is pumped through a
// timer while a run is in flight, so every state change stays on the UI thread.
func (in *Installer) View() {
	c := ui.Current()
	installDesign(c)
	rev := in.ensureRev()
	ui.Dynamic(func() {
		rev.Get()
		in.viewBody(c)
	})
}

// installDesign installs the desk palette for both appearances so the wizard
// follows a live system theme switch without restarting.
func installDesign(c *ui.Context) {
	current := ui.Untrack(c.Theme)
	if current.Font == design.FontFamily && current.Radius == design.RadiusControl {
		return
	}
	base := *current
	light := base
	light.Dark = false
	design.ApplyTheme(&light, design.For(&light))
	dark := base
	dark.Dark = true
	design.ApplyTheme(&dark, design.For(&dark))
	c.SetThemes(&light, &dark)
}

func (in *Installer) viewBody(c *ui.Context) {
	in.Pump()
	if in.Status == StatusRunning || in.events != nil {
		cancel := c.After(16*time.Millisecond, func() {
			in.Pump()
			in.bump()
		})
		ui.OnCleanup(cancel)
	}
	p := design.For(c.Theme())
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Shell)).Children(func() {
		kit.WindowTitleBar(kit.TitleBarOptions{
			Icon:             in.Icon,
			Mark:             titleBarMark(in.AppName),
			Title:            in.AppName,
			Subtitle:         "安装程序",
			IsMaximized:      in.IsMaximized,
			OnMinimize:       in.Minimize,
			OnToggleMaximize: in.ToggleMaximize,
			OnClose:          in.requestClose,
		})
		ui.Column().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.Background(p.Paper),
			s.Padding(design.Space5, design.Space8),
			s.Gap(design.Space3),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(design.Space1)).Children(func() {
				ui.Text(productTitle(in.AppName, in.Version)).Style(
					s.FontSize(design.TypeSubtitleSize),
					s.LineHeight(design.TypeSubtitleLine),
					s.FontWeight(600),
				)
				ui.Text(in.subtitle()).Style(
					s.FontSize(design.TypeSmallSize),
					s.LineHeight(design.TypeSmallLine),
					s.TextColor(p.InkMuted),
				)
			})
			switch in.Status {
			case StatusRunning:
				in.runningStep(p)
			case StatusDone:
				in.doneStep(p)
			case StatusFailed:
				in.failedStep(p)
			default:
				in.welcomeStep(p)
			}
		})
	})
	pickerOpen := in.pickerSignal()
	ui.Watch(pickerOpen.Get, func(open, _ bool) {
		in.pickerOpen = open
	})
	kit.Dialog(pickerOpen, func() {
		in.picker.View(
			func(path string) {
				in.applyChosenLocation(path)
				in.setPickerOpen(false)
				in.bump()
			},
			func() {
				in.setPickerOpen(false)
				in.bump()
			},
		)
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

func (in *Installer) welcomeStep(p design.Palette) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(design.Space4),
		s.Gap(design.Space3),
		s.Background(p.Sheet),
		s.Radius(design.RadiusSheet),
		s.BorderWidth(1),
		s.BorderColor(p.Rule.Alpha(0.7)),
		motionSurface,
	).Children(func() {
		ui.Text("安装位置").Style(s.FontSize(design.TypeSmallSize), s.FontWeight(600), s.TextColor(p.Ink))
		kit.TextInput(&in.TargetDir).Style(
			s.Width(s.Fill),
			s.Height(design.ControlHeightLarge),
			s.Padding(0, design.Space3),
			s.Radius(design.RadiusControl),
			s.Background(p.Field),
			s.BorderWidth(1),
			s.BorderColor(p.Rule),
			motionHover,
		)
		ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space3), s.Align(s.Center)).Children(func() {
			browse := textAction(p, "浏览…").Disabled(in.browsing)
			browse.OnClick(func() {
				if in.Update != nil {
					in.browsing = true
					in.bump()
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
							in.bump()
						})
					}()
				} else {
					in.openFallbackPicker()
					in.bump()
				}
			})
			textAction(p, "恢复默认位置").OnClick(func() {
				in.cleanupCreatedDir()
				in.TargetDir = in.DefaultDir
				in.bump()
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.Rule))
		if in.StartMenuDir != "" || in.DesktopDir != "" {
			in.optionRow(p, &in.CreateShortcut, "创建桌面和开始菜单快捷方式")
		}
		in.optionRow(p, &in.StartWhenDone, "安装完成后启动 "+in.AppName)
	})
	ui.Spacer().Style(s.Grow(1))
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space2), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		quietButton(p, "退出安装").OnClick(func() {
			in.requestClose()
		})
		primaryButton("安装").OnClick(func() {
			in.Start()
		})
	})
}

func (in *Installer) optionRow(p design.Palette, value *bool, label string) {
	ui.Row().Style(s.Gap(design.Space2), s.Align(s.Center)).Children(func() {
		kit.Switch(value, label)
		ui.Text(label).Style(
			s.FontSize(design.TypeSmallSize),
			s.LineHeight(design.TypeSmallLine),
			s.TextColor(p.Ink),
		)
	})
}

func (in *Installer) runningStep(p design.Palette) {
	ui.ProgressBar(in.Progress).Style(s.Width(s.Fill))
	ui.Column().Style(s.Width(s.Fill), s.Gap(design.Space1)).Children(func() {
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
			ui.Row().Style(s.Gap(design.Space2), s.Align(s.Center)).Children(func() {
				ui.Text(mark).Style(s.FontSize(design.TypeSmallSize), s.TextColor(color), s.Width(12))
				ui.Text(install.PhaseLabel(phase)).Style(
					s.FontSize(design.TypeSmallSize),
					s.LineHeight(design.TypeSmallLine),
					s.TextColor(color),
				)
			})
		}
	})
	ui.Spacer().Style(s.Grow(1))
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		quietButton(p, "取消安装").OnClick(func() {
			in.Quit()
			in.Status = StatusWelcome
			in.bump()
		})
	})
}

func (in *Installer) doneStep(p design.Palette) {
	willLaunch := in.StartWhenDone && in.Launch != nil
	ui.Text("程序已安装到 "+in.TargetDir).Style(
		s.FontSize(design.TypeSmallSize),
		s.LineHeight(design.TypeBodyLine),
		s.TextColor(p.InkMuted),
		s.MaxLines(2),
	)
	if willLaunch {
		ui.Text("点击“完成并启动”打开 "+in.AppName+"。").
			Style(s.FontSize(design.TypeSmallSize), s.LineHeight(design.TypeSmallLine), s.TextColor(p.InkMuted))
	} else {
		ui.Text("点击“完成”关闭安装程序。").
			Style(s.FontSize(design.TypeSmallSize), s.LineHeight(design.TypeSmallLine), s.TextColor(p.InkMuted))
	}
	if in.LaunchErr != "" {
		ui.Text(in.LaunchErr).Style(
			s.FontSize(design.TypeSmallSize),
			s.LineHeight(design.TypeSmallLine),
			s.TextColor(p.Danger),
			s.MaxLines(2),
		)
	}
	ui.Spacer().Style(s.Grow(1))
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space2), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		if in.LaunchErr != "" {
			quietButton(p, "关闭").OnClick(func() {
				in.requestClose()
			})
		}
		label := "完成"
		if willLaunch {
			label = "完成并启动"
			if in.LaunchErr != "" {
				label = "重试启动"
			}
		}
		primaryButton(label).OnClick(func() {
			in.finish()
		})
	})
}

func (in *Installer) failedStep(p design.Palette) {
	ui.Text(in.Err).Style(
		s.FontSize(design.TypeSmallSize),
		s.LineHeight(design.TypeBodyLine),
		s.TextColor(p.Danger),
	)
	ui.Text("可以修改安装位置后重试；已经写入的文件会留在原处。").
		Style(s.FontSize(design.TypeCaptionSize), s.LineHeight(design.TypeCaptionLine), s.TextColor(p.InkTertiary))
	ui.Spacer().Style(s.Grow(1))
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space2), s.Justify(s.End)).Children(func() {
		quietButton(p, "返回").OnClick(func() {
			in.Status = StatusWelcome
			in.Err = ""
			in.bump()
		})
		primaryButton("重试").OnClick(func() {
			in.Start()
		})
	})
}

func primaryButton(label string) ui.Element {
	return ui.PrimaryButton(label).Style(
		s.Cursor(s.CursorPointer),
		s.Height(design.ControlHeightLarge),
		s.Padding(0, design.Space4),
		s.Radius(design.RadiusControl),
		s.FontSize(design.TypeUISize),
		s.FontWeight(600),
		s.Pressed(s.Scale(0.97)),
		motionPress,
	)
}

func quietButton(p design.Palette, label string) ui.Element {
	return ui.Button(label).Style(
		s.Cursor(s.CursorPointer),
		s.Height(design.ControlHeightLarge),
		s.Padding(0, design.Space3),
		s.Radius(design.RadiusControl),
		s.Background(s.Transparent),
		s.BorderWidth(1),
		s.BorderColor(p.Rule),
		s.TextColor(p.Ink),
		s.FontSize(design.TypeSmallSize),
		s.Hover(s.Background(p.Hover)),
		s.Pressed(s.Scale(0.97)),
		motionPress,
	)
}

func textAction(p design.Palette, label string) ui.Element {
	return ui.Button(label).Style(
		s.Cursor(s.CursorPointer),
		s.Height(design.ControlHeightSmall),
		s.Padding(0, design.Space2),
		s.Radius(design.RadiusTight),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.BorderColor(s.Transparent),
		s.TextColor(p.InkMuted),
		s.FontSize(design.TypeCaptionSize),
		s.Hover(s.Background(p.Hover), s.TextColor(p.Accent)),
		s.Pressed(s.Scale(0.97)),
		motionPress,
	)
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
