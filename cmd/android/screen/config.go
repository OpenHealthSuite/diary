package screen

import (
	"context"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	gwidget "gioui.org/widget"

	"github.com/openhealthsuite/diary/cmd/android/app"
	"github.com/openhealthsuite/diary/cmd/android/theme"
	"github.com/openhealthsuite/diary/cmd/android/widget"
)

type ConfigScreen struct {
	state *app.State
	th    *theme.Theme

	newEd      gwidget.Editor
	labelEds   map[string]*gwidget.Editor
	updateBtns map[string]*gwidget.Clickable
	deleteBtns map[string]*gwidget.Clickable
	createBtn  gwidget.Clickable

	urlEd    gwidget.Editor
	keyIdEd  gwidget.Editor
	secretEd gwidget.Editor
	testBtn  gwidget.Clickable

	exportCsvBtn gwidget.Clickable
	exportDbBtn  gwidget.Clickable

	cfgScroll  widget.ScrollView
	cfgVersion int
}

func NewConfigScreen(state *app.State, th *theme.Theme) *ConfigScreen {
	s := &ConfigScreen{
		state:      state,
		th:         th,
		labelEds:   map[string]*gwidget.Editor{},
		updateBtns: map[string]*gwidget.Clickable{},
		deleteBtns: map[string]*gwidget.Clickable{},
	}
	s.newEd.SingleLine = true
	s.urlEd.SingleLine = true
	s.keyIdEd.SingleLine = true
	s.secretEd.SingleLine = true

	srvCfg := state.ServerConfig
	if srvCfg.URL == "" {
		srvCfg.URL = app.DefaultServerURL()
	}
	s.urlEd.SetText(srvCfg.URL)
	s.keyIdEd.SetText(srvCfg.KeyID)
	s.secretEd.SetText(srvCfg.Secret)
	return s
}

func (s *ConfigScreen) HandleEvents(gtx layout.Context) {
	st := s.state
	ctx := context.Background()
	interactive := st.Modal == app.ModalNone

	st.PollServerTest()
	st.PollExport()

	createClicked := s.createBtn.Clicked(gtx)
	updatedKey := ""
	deletedKey := ""
	for k, btn := range s.updateBtns {
		if btn.Clicked(gtx) && updatedKey == "" {
			updatedKey = k
		}
	}
	for k, btn := range s.deleteBtns {
		if btn.Clicked(gtx) && deletedKey == "" {
			deletedKey = k
		}
	}

	if interactive {
		if s.exportCsvBtn.Clicked(gtx) {
			st.ExportCSV()
		}
		if s.exportDbBtn.Clicked(gtx) {
			st.ExportDatabase()
		}
		if s.testBtn.Clicked(gtx) {
			st.TestServer(s.urlEd.Text(), strings.TrimSpace(s.keyIdEd.Text()), strings.TrimSpace(s.secretEd.Text()))
		}
		if createClicked {
			if label := strings.TrimSpace(s.newEd.Text()); label != "" {
				_ = st.CreateMetric(ctx, label)
				s.newEd.SetText("")
			}
		}
		if updatedKey != "" {
			_ = st.UpdateMetricLabel(ctx, updatedKey, s.labelEds[updatedKey].Text())
		}
		if deletedKey != "" {
			_ = st.DeleteMetric(ctx, deletedKey)
		}
	}
}

func (s *ConfigScreen) Layout(gtx layout.Context) layout.Dimensions {
	st := s.state

	if s.cfgVersion != st.Version {
		s.reseed()
		s.cfgVersion = st.Version
	}

	th := s.th
	return s.cfgScroll.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Pad, Bottom: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return th.BoldLabel(th.TextHeading, "Config").Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !st.ApiPanelUnlocked {
					return layout.Dimensions{}
				}
				return s.serverContainer(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.metricsContainer(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.dataContainer(gtx)
			}),
		)
	})
}

func (s *ConfigScreen) reseed() {
	st := s.state
	for k := range s.labelEds {
		if _, ok := st.MetricConfig[k]; !ok {
			delete(s.labelEds, k)
			delete(s.updateBtns, k)
			delete(s.deleteBtns, k)
		}
	}
	for k, cfg := range st.MetricConfig {
		ed, ok := s.labelEds[k]
		if !ok {
			ed = &gwidget.Editor{}
			ed.SingleLine = true
			s.labelEds[k] = ed
			s.updateBtns[k] = &gwidget.Clickable{}
			s.deleteBtns[k] = &gwidget.Clickable{}
		}
		ed.SetText(cfg.Label)
	}
}

func (s *ConfigScreen) metricsContainer(gtx layout.Context) layout.Dimensions {
	th := s.th

	boxW := gtx.Constraints.Max.X - gtx.Dp(32)
	if maxW := gtx.Dp(350); boxW > maxW {
		boxW = maxW
	}
	if boxW < 0 {
		boxW = 0
	}

	return layout.Inset{Top: th.Gap, Bottom: th.Gap, Left: th.Gap, Right: th.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cgtx := gtx
		cgtx.Constraints.Min.X = boxW
		cgtx.Constraints.Max.X = boxW

		return layout.Background{}.Layout(cgtx,
			func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Constraints.Min.X, gtx.Constraints.Min.Y
				defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, th.Fg)
				bp := gtx.Dp(th.BorderPx)
				defer op.Offset(image.Pt(bp, bp)).Push(gtx.Ops).Pop()
				defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w-2*bp, h-2*bp)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, th.Bg)
				return layout.Dimensions{Size: image.Pt(w, h)}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{
					Top:    th.PadSmall,
					Bottom: th.Pad,
					Left:   th.Pad,
					Right:  th.Pad,
				}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return s.metricsContent(gtx)
				})
			},
		)
	})
}

func (s *ConfigScreen) metricsContent(gtx layout.Context) layout.Dimensions {
	st := s.state
	th := s.th

	children := []layout.FlexChild{}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := th.BoldLabel(th.TextSubhead, "Metrics")
		l.Alignment = text.Middle
		return l.Layout(gtx)
	}))

	for _, k := range st.MetricKeys() {
		k := k
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.metricRow(gtx, k)
			})
		}))
	}

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.PadSmall)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					cgtx := gtx
					cgtx.Constraints.Min.X = gtx.Constraints.Max.X
					return widget.Input(cgtx, th, &s.newEd, "New metric...")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b := &widget.Button{
						Clickable: &s.createBtn,
						Text:      "Create",
						TextSize:  th.TextButton,
						PadH:      th.Gap,
						PadV:      th.PadSmall,
					}
					return b.Layout(gtx, th)
				}),
			)
		})
	}))

	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (s *ConfigScreen) dataContainer(gtx layout.Context) layout.Dimensions {
	th := s.th

	boxW := gtx.Constraints.Max.X - gtx.Dp(32)
	if maxW := gtx.Dp(350); boxW > maxW {
		boxW = maxW
	}
	if boxW < 0 {
		boxW = 0
	}

	return layout.Inset{Top: th.Gap, Bottom: th.Gap, Left: th.Gap, Right: th.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cgtx := gtx
		cgtx.Constraints.Min.X = boxW
		cgtx.Constraints.Max.X = boxW

		return layout.Background{}.Layout(cgtx,
			func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Constraints.Min.X, gtx.Constraints.Min.Y
				defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, th.Fg)
				bp := gtx.Dp(th.BorderPx)
				defer op.Offset(image.Pt(bp, bp)).Push(gtx.Ops).Pop()
				defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w-2*bp, h-2*bp)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, th.Bg)
				return layout.Dimensions{Size: image.Pt(w, h)}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{
					Top:    th.PadSmall,
					Bottom: th.Pad,
					Left:   th.Pad,
					Right:  th.Pad,
				}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return s.dataContent(gtx)
				})
			},
		)
	})
}

func (s *ConfigScreen) dataContent(gtx layout.Context) layout.Dimensions {
	st := s.state
	th := s.th

	children := []layout.FlexChild{}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := th.BoldLabel(th.TextSubhead, "Data Management")
		l.Alignment = text.Middle
		return l.Layout(gtx)
	}))

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.PadSmall)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b := &widget.Button{
						Clickable: &s.exportCsvBtn,
						Text:      "Download CSV",
						TextSize:  th.TextButton,
						PadH:      th.Gap,
						PadV:      th.PadSmall,
					}
					return b.Layout(gtx, th)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b := &widget.Button{
						Clickable: &s.exportDbBtn,
						Text:      "Download DB",
						TextSize:  th.TextButton,
						PadH:      th.Gap,
						PadV:      th.PadSmall,
					}
					return b.Layout(gtx, th)
				}),
			)
		})
	}))

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			statusText := st.ExportStatus
			if st.Exporting {
				statusText = "Exporting..."
			}
			if statusText == "" {
				return layout.Dimensions{}
			}
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return th.Label(th.TextSmall, statusText).Layout(gtx)
			})
		})
	}))

	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (s *ConfigScreen) serverContainer(gtx layout.Context) layout.Dimensions {
	th := s.th

	boxW := gtx.Constraints.Max.X - gtx.Dp(32)
	if maxW := gtx.Dp(350); boxW > maxW {
		boxW = maxW
	}
	if boxW < 0 {
		boxW = 0
	}

	return layout.Inset{Top: th.Gap, Bottom: th.Gap, Left: th.Gap, Right: th.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cgtx := gtx
		cgtx.Constraints.Min.X = boxW
		cgtx.Constraints.Max.X = boxW

		return layout.Background{}.Layout(cgtx,
			func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Constraints.Min.X, gtx.Constraints.Min.Y
				defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, th.Fg)
				bp := gtx.Dp(th.BorderPx)
				defer op.Offset(image.Pt(bp, bp)).Push(gtx.Ops).Pop()
				defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w-2*bp, h-2*bp)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, th.Bg)
				return layout.Dimensions{Size: image.Pt(w, h)}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{
					Top:    th.PadSmall,
					Bottom: th.Pad,
					Left:   th.Pad,
					Right:  th.Pad,
				}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return s.serverContent(gtx)
				})
			},
		)
	})
}

func (s *ConfigScreen) serverContent(gtx layout.Context) layout.Dimensions {
	st := s.state
	th := s.th

	children := []layout.FlexChild{}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := th.BoldLabel(th.TextSubhead, "Server")
		l.Alignment = text.Middle
		return l.Layout(gtx)
	}))

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			cgtx := gtx
			cgtx.Constraints.Min.X = gtx.Constraints.Max.X
			return widget.Input(cgtx, th, &s.urlEd, "Server URL...")
		})
	}))

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			cgtx := gtx
			cgtx.Constraints.Min.X = gtx.Constraints.Max.X
			return widget.Input(cgtx, th, &s.keyIdEd, "API key id (optional)")
		})
	}))

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			cgtx := gtx
			cgtx.Constraints.Min.X = gtx.Constraints.Max.X
			return widget.Input(cgtx, th, &s.secretEd, "API key secret (optional)")
		})
	}))

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.PadSmall)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b := &widget.Button{
						Clickable: &s.testBtn,
						Text:      "Test",
						TextSize:  th.TextButton,
						PadH:      th.Gap,
						PadV:      th.PadSmall,
					}
					return b.Layout(gtx, th)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					statusText := st.ServerStatus
					if st.ServerTesting {
						statusText = "Testing..."
					}
					if statusText == "" {
						return layout.Dimensions{}
					}
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return th.Label(th.TextSmall, statusText).Layout(gtx)
					})
				}),
			)
		})
	}))

	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (s *ConfigScreen) metricRow(gtx layout.Context, k string) layout.Dimensions {
	th := s.th
	ed, ok := s.labelEds[k]
	if !ok {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.PadSmall)}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			cgtx := gtx
			cgtx.Constraints.Min.X = gtx.Constraints.Max.X
			return widget.Input(cgtx, th, ed, "")
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			b := &widget.Button{
				Clickable: s.updateBtns[k],
				Text:      "Update",
				TextSize:  th.TextButton,
				PadH:      th.Gap,
				PadV:      th.PadSmall,
			}
			return b.Layout(gtx, th)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			b := &widget.Button{
				Clickable: s.deleteBtns[k],
				Text:      "Delete",
				TextSize:  th.TextButton,
				PadH:      th.Gap,
				PadV:      th.PadSmall,
			}
			return b.Layout(gtx, th)
		}),
	)
}
