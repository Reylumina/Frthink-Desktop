package installer

import (
	"fmt"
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
func (wizard *Installer) View() {
	c := ui.Current()
	applyDeskTheme(c)
	rev := wizard.ensureRev()
	ui.Dynamic(func() {
		rev.Get()
		wizard.renderBody(c)
	})
}

// applyDeskTheme installs the desk palette for both appearances so the wizard
// follows a live system theme switch without restarting.
func applyDeskTheme(c *ui.Context) {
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

func (wizard *Installer) renderBody(c *ui.Context) {
	wizard.Pump()
	if wizard.Status == StatusRunning || wizard.events != nil {
		cancel := c.After(16*time.Millisecond, func() {
			wizard.Pump()
			wizard.bump()
		})
		ui.OnCleanup(cancel)
	}
	p := design.For(c.Theme())
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Shell)).Children(func() {
		kit.WindowTitleBar(kit.TitleBarOptions{
			Icon:             wizard.Icon,
			Mark:             titleBarMark(wizard.AppName),
			Title:            wizard.AppName,
			Subtitle:         "安装程序",
			IsMaximized:      wizard.IsMaximized,
			OnMinimize:       wizard.Minimize,
			OnToggleMaximize: wizard.ToggleMaximize,
			OnClose:          wizard.requestClose,
		})
		ui.Column().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.Background(p.Paper),
			s.Padding(design.Space5, design.Space8),
			s.Gap(design.Space3),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(design.Space1)).Children(func() {
				ui.Text(productTitle(wizard.AppName, wizard.Version)).Style(
					s.FontSize(design.TypeSubtitleSize),
					s.LineHeight(design.TypeSubtitleLine),
					s.FontWeight(600),
				)
				ui.Text(wizard.subtitle()).Style(
					s.FontSize(design.TypeSmallSize),
					s.LineHeight(design.TypeSmallLine),
					s.TextColor(p.InkMuted),
				)
			})
			switch wizard.Status {
			case StatusRunning:
				wizard.runningStep(p)
			case StatusDone:
				wizard.doneStep(p)
			case StatusFailed:
				wizard.failedStep(p)
			default:
				wizard.welcomeStep(p)
			}
		})
	})
	pickerOpen := wizard.pickerSignal()
	ui.Watch(pickerOpen.Get, func(open, _ bool) {
		wizard.pickerOpen = open
	})
	kit.Dialog(pickerOpen, func() {
		wizard.picker.View(
			func(path string) {
				wizard.applyChosenLocation(path)
				wizard.setPickerOpen(false)
				wizard.bump()
			},
			func() {
				wizard.setPickerOpen(false)
				wizard.bump()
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

func (wizard *Installer) subtitle() string {
	switch wizard.Status {
	case StatusRunning:
		return "正在安装，请稍候。"
	case StatusDone:
		return "安装完成。"
	case StatusFailed:
		return "安装没有完成。"
	default:
	}
	return "选择安装位置，然后开始安装。"
}

func (wizard *Installer) welcomeStep(p design.Palette) {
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
		kit.TextInput(&wizard.TargetDir).Style(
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
			browse := textAction(p, "浏览…").Disabled(wizard.browsing)
			browse.OnClick(func() {
				if wizard.Update != nil {
					wizard.browsing = true
					wizard.bump()
					go func() {
						path, ok, fallback := pickFolderNative("选择安装位置")
						wizard.Update(func() {
							wizard.browsing = false
							switch {
							case ok:
								wizard.applyChosenLocation(path)
							case fallback:
								wizard.openFallbackPicker()
							}
							wizard.bump()
						})
					}()
				} else {
					wizard.openFallbackPicker()
					wizard.bump()
				}
			})
			textAction(p, "恢复默认位置").OnClick(func() {
				wizard.cleanupCreatedDir()
				wizard.TargetDir = wizard.DefaultDir
				wizard.bump()
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.Rule))
		if wizard.StartMenuDir != "" || wizard.DesktopDir != "" {
			wizard.optionRow(p, &wizard.CreateShortcut, "创建桌面和开始菜单快捷方式")
		}
		wizard.optionRow(p, &wizard.StartWhenDone, "安装完成后启动 "+wizard.AppName)
	})
	ui.Spacer().Style(s.Grow(1))
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space2), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		quietButton(p, "退出安装").OnClick(func() {
			wizard.requestClose()
		})
		primaryButton("安装").OnClick(func() {
			wizard.Start()
		})
	})
}

func (wizard *Installer) optionRow(p design.Palette, value *bool, label string) {
	ui.Row().Style(s.Gap(design.Space2), s.Align(s.Center)).Children(func() {
		kit.Switch(value, label)
		ui.Text(label).Style(
			s.FontSize(design.TypeSmallSize),
			s.LineHeight(design.TypeSmallLine),
			s.TextColor(p.Ink),
		)
	})
}

func (wizard *Installer) runningStep(p design.Palette) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Grow(1),
		s.Gap(design.Space2),
	).Children(func() {
		stepStatusHeader(p, "正在安装", kit.StatusActive, phaseCounter(wizard.Phase))
		kit.ProgressReadout("安装进度", "", wizard.Progress)
		phaseStepper(p, wizard.Phase)
		ui.Spacer().Style(s.Grow(1))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			quietButton(p, "取消安装").OnClick(func() {
				wizard.Quit()
				wizard.Status = StatusWelcome
				wizard.bump()
			})
		})
	})
}

func (wizard *Installer) doneStep(p design.Palette) {
	willLaunch := wizard.StartWhenDone && wizard.Launch != nil
	stepStatusHeader(p, "安装完成", kit.StatusSuccess, "")
	ui.Text("程序已安装到 "+wizard.TargetDir).Style(
		s.FontSize(design.TypeSmallSize),
		s.LineHeight(design.TypeSmallLine),
		s.TextColor(p.InkMuted),
		s.MaxLines(2),
	)
	switch {
	case wizard.LaunchErr != "":
		kit.ErrorCallout(wizard.LaunchErr, "安装已经完成，但没能打开程序。可以点击“重试启动”再试一次，或关闭安装程序。", "", nil)
	case willLaunch:
		ui.Text("点击“完成并启动”打开 "+wizard.AppName+"。").Style(
			s.FontSize(design.TypeSmallSize),
			s.LineHeight(design.TypeSmallLine),
			s.TextColor(p.InkMuted),
		)
	default:
		ui.Text("点击“完成”关闭安装程序。").Style(
			s.FontSize(design.TypeSmallSize),
			s.LineHeight(design.TypeSmallLine),
			s.TextColor(p.InkMuted),
		)
	}
	ui.Spacer().Style(s.Grow(1))
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space2), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		if wizard.LaunchErr != "" {
			quietButton(p, "关闭").OnClick(func() {
				wizard.requestClose()
			})
		}
		label := "完成"
		if willLaunch {
			label = "完成并启动"
			if wizard.LaunchErr != "" {
				label = "重试启动"
			}
		}
		primaryButton(label).OnClick(func() {
			wizard.finish()
		})
	})
}

func (wizard *Installer) failedStep(p design.Palette) {
	stepStatusHeader(p, "安装失败", kit.StatusDanger, "")
	kit.ErrorCallout(wizard.Err, "返回可修改安装位置后重试；已写入的文件会保留在原处。", "", nil)
	ui.Spacer().Style(s.Grow(1))
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space2), s.Justify(s.End)).Children(func() {
		quietButton(p, "返回").OnClick(func() {
			wizard.Status = StatusWelcome
			wizard.Err = ""
			wizard.bump()
		})
		primaryButton("重试").OnClick(func() {
			wizard.Start()
		})
	})
}

const (
	stepNodeSize  float32 = 20
	stepRowHeight float32 = 34
)

var installPhases = [...]install.Phase{
	install.PhasePrepare,
	install.PhaseWrite,
	install.PhaseShortcut,
	install.PhaseRegister,
}

type stepState int

const (
	stepPending stepState = iota
	stepActive
	stepDone
)

func stepStatusHeader(p design.Palette, badge string, tone kit.StatusTone, meta string) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Gap(design.Space3),
		s.Align(s.Center),
	).Children(func() {
		kit.StatusBadge(badge, tone)
		if meta != "" {
			ui.Spacer().Style(s.Grow(1))
			ui.Text(meta).Style(
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.FontFeatures("tnum"),
				s.MaxLines(1),
				s.TextColor(p.InkTertiary),
			)
		}
	})
}

func phaseCounter(phase install.Phase) string {
	step := min(max(int(phase)+1, 1), len(installPhases))
	return fmt.Sprintf("阶段 %d/%d", step, len(installPhases))
}

func phaseStepper(p design.Palette, current install.Phase) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.For(installPhases[:], func(phase install.Phase) install.Phase { return phase }, func(phase install.Phase) {
			phaseRow(p, phase, stepStateFor(phase, current), phase == installPhases[len(installPhases)-1])
		})
	})
}

func stepStateFor(phase, current install.Phase) stepState {
	switch {
	case current > phase:
		return stepDone
	case current == phase:
		return stepActive
	default:
		return stepPending
	}
}

func phaseRow(p design.Palette, phase install.Phase, state stepState, last bool) {
	height := stepRowHeight
	if last {
		height = stepNodeSize
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Gap(design.Space3),
		s.MinHeight(height),
		s.Align(s.Stretch),
	).Children(func() {
		ui.Column().Style(
			s.Width(stepNodeSize),
			s.Align(s.Center),
		).Children(func() {
			stepNode(state)
			if last {
				return
			}
			ui.Box().Style(
				s.Width(2),
				s.Grow(1),
				s.MinHeight(design.Space1),
				s.Radius(design.RadiusPill),
				s.Background(stepConnectorColor(p, state)),
			)
		})
		ui.Row().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(stepNodeSize),
			s.AlignSelf(s.Start),
			s.Align(s.Center),
			s.Gap(design.Space2),
		).Children(func() {
			ui.Text(install.PhaseLabel(phase)).Style(
				s.FontSize(design.TypeSmallSize),
				s.LineHeight(design.TypeSmallLine),
				s.MaxLines(1),
				s.TextColor(stepLabelColor(p, state)),
			)
			ui.Spacer().Style(s.Grow(1))
			ui.Text(stepStateLabel(state)).Style(
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.MaxLines(1),
				s.TextColor(stepStateColor(p, state)),
			)
		})
	})
}

func stepNode(state stepState) {
	c := ui.Current()
	switch state {
	case stepDone:
		ui.Box().Style(
			s.Width(stepNodeSize),
			s.Height(stepNodeSize),
			s.Radius(design.RadiusPill),
			s.NoShrink(true),
			s.Align(s.Center),
			s.Justify(s.Center),
			kit.DeskStyle(c, func(p design.Palette) s.Attr {
				return s.Background(p.Success)
			}),
		).Children(func() {
			ui.Icon(kit.IconCheck).Style(
				s.Width(14),
				s.Height(14),
				kit.DeskStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.Sheet)
				}),
			)
		})
	case stepActive:
		kit.Spinner(kit.SpinnerRing, stepNodeSize).Label("当前安装步骤")
	default:
		ui.Box().Style(
			s.Width(stepNodeSize),
			s.Height(stepNodeSize),
			s.Radius(design.RadiusPill),
			s.NoShrink(true),
			kit.DeskStyle(c, func(p design.Palette) s.Attr {
				return s.Of(
					s.BorderWidth(1),
					s.BorderColor(p.Rule),
				)
			}),
		)
	}
}

func stepConnectorColor(p design.Palette, state stepState) s.Color {
	if state == stepDone {
		return p.Success.Alpha(0.4)
	}
	return p.Rule
}

func stepStateLabel(state stepState) string {
	switch state {
	case stepDone:
		return "已完成"
	case stepActive:
		return "进行中"
	default:
		return "等待中"
	}
}

func stepLabelColor(p design.Palette, state stepState) s.Color {
	if state == stepPending {
		return p.InkMuted
	}
	return p.Ink
}

func stepStateColor(p design.Palette, state stepState) s.Color {
	switch state {
	case stepDone:
		return p.Success
	case stepActive:
		return p.Accent
	default:
		return p.InkTertiary
	}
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

func folderPlaces(defaultDir string) []filedialog.Place {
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
