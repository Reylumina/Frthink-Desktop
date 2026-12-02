package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/narrative"
)

func (a *App) storyChoicesPanel(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Column(c).FillWidth().Grow(1).Padding(Space5).Gap(Space2).
		Transition(ui.ElementTransition{
			Animation: &springPanel, Colors: true, Position: true,
			Enter: &ui.Motion{Y: 4, Opacity: 0},
		}).Children(func() {
		ui.Row(c).Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "剧情走向").FontSize(TypeBodySize).FontWeight(600).Grow(1)
			if textAction(c, "换一批").Disabled(a.storyChoicesLoading).Clicked() {
				a.suggestStoryChoices(s)
			}
			if textAction(c, "关闭").Clicked() {
				a.storyChoicesOpen = false
			}
		})
		divider(c)
		switch {
		case a.storyChoicesLoading:
			ui.Text(c, "正在构思剧情走向…").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		case a.storyChoicesError != "":
			ui.Text(c, a.storyChoicesError).TextColor(p.Danger).FontSize(TypeCaptionSize)
			if textAction(c, "重试").Clicked() {
				a.suggestStoryChoices(s)
			}
		case len(a.storyChoices) == 0:
			ui.Text(c, "暂无结果，点击「换一批」重试。").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		default:
			ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
				ui.Column(c).Gap(Space2).Children(func() {
					for _, choice := range a.storyChoices {
						a.storyChoiceRow(c, s, choice)
					}
				})
			})
		}
	})
}

func (a *App) storyChoiceRow(c *ui.Context, s *Session, choice narrative.StoryChoice) {
	p := deskPalette(c.Theme())
	row := ui.Column(c).FillWidth().Padding(Space3).Gap(Space2).Radius(RadiusControl).
		Background(p.Hover).Border(1, p.Rule).Transition(motionSurface)
	if row.Hovered() {
		row.Background(p.Sheet).BorderColor(p.Accent.Alpha(0.35))
	}
	row.Children(func() {
		ui.Text(c, choice.Title).FontSize(TypeBodySize).FontWeight(600)
		ui.Text(c, choice.Direction).FontSize(TypeSmallSize).LineHeight(TypeSmallLine).TextColor(p.InkMuted)
		if choice.TensionHook != "" {
			ui.Text(c, "看点："+choice.TensionHook).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		}
		if len(choice.InvolvedEntityIDs) > 0 {
			names := make([]string, 0, len(choice.InvolvedEntityIDs))
			for _, id := range choice.InvolvedEntityIDs {
				name := id
				if page, ok := s.NarrativeState.EntityPages[id]; ok && page.Name != "" {
					name = page.Name
				}
				names = append(names, name)
			}
			ui.Text(c, strings.Join(names, " · ")).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		}
		ui.Row(c).Gap(Space3).AlignItems(ui.Center).Children(func() {
			if textAction(c, "填入输入框").Clicked() {
				s.Draft = choice.RenderInstruction()
				a.storyChoicesOpen = false
				a.Invalidate()
			}
			if quietButton(c, "直接续写").Disabled(s.Streaming).Clicked() {
				a.applyStoryChoice(s, choice)
			}
		})
	})
}

func (a *App) applyStoryChoice(s *Session, choice narrative.StoryChoice) {
	if s.NarrativeError == "" && s.NarrativeGraphError == "" {
		summary := choice.Title + "：" + choice.Direction
		s.ApplyNarrative(a, narrative.PlotNodeDelta{
			PyramidPatch: &narrative.NarrativePyramidPatch{AddedRecentSceneCards: []string{summary}},
		})
	}
	s.Draft = choice.RenderInstruction()
	a.storyChoicesOpen = false
	s.Send(a)
	a.Invalidate()
}

func (a *App) suggestStoryChoices(s *Session) {
	if a.storyChoicesLoading {
		return
	}
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		a.Toast("剧情线读取失败，先修好再试")
		return
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return
	}
	if a.providerAPIKey(provider) == "" {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	tail := tailRunes(s.Editor.String(), 2500)
	a.storyChoicesLoading = true
	a.storyChoicesError = ""
	a.storyChoicesRun++
	run := a.storyChoicesRun

	client := a.newProviderClient(provider, a.providerAPIKey(provider))
	request := llm.NewRequest(provider.ResolvedModel(), narrative.BuildStoryChoiceMessages(s.NarrativeState, a.storyChoiceContext(s), tail, 3))
	request.Stream = false
	request.Temperature = narrative.SuggestedStoryChoiceTemperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens < 2048 {
		request.MaxTokens = 2048
	}
	request.FailOnLength = true

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		raw, err := client.Complete(ctx, request)
		if err != nil {
			a.runOnUI(func() {
				if a.session != s || a.storyChoicesRun != run {
					return
				}
				a.storyChoicesLoading = false
				a.storyChoicesError = "生成失败：" + err.Error()
				a.Invalidate()
			})
			return
		}
		choices, parseErr := narrative.ParseStoryChoices(raw, 3)
		a.runOnUI(func() {
			if a.session != s || a.storyChoicesRun != run {
				return
			}
			a.storyChoicesLoading = false
			if parseErr != nil {
				a.storyChoicesError = parseErr.Error()
				a.Invalidate()
				return
			}
			a.storyChoices = choices
			a.storyChoicesError = ""
			a.Invalidate()
		})
	}()
}
