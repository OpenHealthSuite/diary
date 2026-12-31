package screen

import (
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	gwidget "gioui.org/widget"

	"github.com/openhealthsuite/diary/cmd/android/app"
	"github.com/openhealthsuite/diary/cmd/android/app/service"
	"github.com/openhealthsuite/diary/cmd/android/theme"
	"github.com/openhealthsuite/diary/cmd/android/widget"
)

type LogsScreen struct {
	state *app.State
	th    *theme.Theme

	dayEditor gwidget.Editor
	prevBtn   gwidget.Clickable
	nextBtn   gwidget.Clickable
	addBtn    gwidget.Clickable
	dayErr    string
	lastDay   string

	editBtns map[string]*gwidget.Clickable

	pageScroll widget.ScrollView
	form       *LogForm
}

func NewLogsScreen(state *app.State, th *theme.Theme) *LogsScreen {
	s := &LogsScreen{
		state:    state,
		th:       th,
		editBtns: map[string]*gwidget.Clickable{},
	}
	s.dayEditor.SingleLine = true
	s.form = NewLogForm(state, th)
	return s
}

func (s *LogsScreen) HandleEvents(gtx layout.Context) {
	s.handleEvents(gtx)
	s.form.drainAndHandle(gtx)
}

func (s *LogsScreen) Layout(gtx layout.Context) layout.Dimensions {
	s.syncDayField()

	th := s.th
	return s.pageScroll.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.daySelector(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.controlsRow(gtx)
			}),
			layout.Rigid(s.topMetric),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: th.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return s.logsArea(gtx)
				})
			}),
		)
	})
}

func (s *LogsScreen) topMetric(gtx layout.Context) layout.Dimensions {
	if s.state.TopMetric != nil {
		txt := fmt.Sprintf("%.0f %s Total", s.state.TopMetricTotal, s.state.TopMetric.Label)
		l := s.th.BoldLabel(s.th.TextHeading, txt)
		l.Alignment = text.Middle
		return layout.Inset{Top: s.th.Pad, Bottom: s.th.Pad}.Layout(gtx, l.Layout)
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
}

func (s *LogsScreen) LayoutModal(gtx layout.Context) layout.Dimensions {
	return s.form.Layout(gtx)
}

func (s *LogsScreen) syncDayField() {
	dayStr := s.state.CurrentDay.Format("2006-01-02")
	if dayStr != s.lastDay {
		s.dayEditor.SetText(dayStr)
		s.lastDay = dayStr
		s.dayErr = ""
	}
}

func (s *LogsScreen) handleEvents(gtx layout.Context) {
	st := s.state
	interactive := st.Modal == app.ModalNone

	for {
		ev, ok := s.dayEditor.Update(gtx)
		if !ok {
			break
		}
		if _, isSubmit := ev.(gwidget.SubmitEvent); isSubmit && interactive {
			s.commitDay()
		}
	}

	prev := s.prevBtn.Clicked(gtx)
	next := s.nextBtn.Clicked(gtx)
	add := s.addBtn.Clicked(gtx)
	editedID := ""
	for id, btn := range s.editBtns {
		if btn.Clicked(gtx) && editedID == "" {
			editedID = id
		}
	}

	live := map[string]bool{}
	for _, l := range st.Logs {
		live[l.ID] = true
	}
	for id := range s.editBtns {
		if !live[id] {
			delete(s.editBtns, id)
		}
	}

	if !interactive {
		return
	}
	if prev {
		_ = st.ShiftDay(-1)
	}
	if next {
		_ = st.ShiftDay(1)
	}
	if add {
		st.OpenAddLog()
	}
	if editedID != "" {
		st.OpenEditLog(editedID)
	}
}

func (s *LogsScreen) commitDay() {
	d, err := time.Parse("2006-01-02", s.dayEditor.Text())
	if err != nil {
		s.dayErr = "Use the format YYYY-MM-DD"
		return
	}
	s.dayErr = ""
	_ = s.state.SetDay(d)
}

func (s *LogsScreen) daySelector(gtx layout.Context) layout.Dimensions {
	th := s.th

	rowWidget := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{
			Axis:      layout.Horizontal,
			Alignment: layout.Middle,
			Gap:       gtx.Dp(th.Gap),
		}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				b := &widget.Button{
					Clickable: &s.prevBtn,
					Text:      "<",
					TextSize:  th.TextButtonLarge,
					Bold:      true,
					PadH:      th.Pad,
					PadV:      th.PadSmall,
				}
				return b.Layout(gtx, th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				cgtx := gtx
				fieldW := gtx.Dp(130)
				cgtx.Constraints.Min.X = fieldW
				cgtx.Constraints.Max.X = fieldW
				return widget.Input(cgtx, th, &s.dayEditor, "")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				b := &widget.Button{
					Clickable: &s.nextBtn,
					Text:      ">",
					TextSize:  th.TextButtonLarge,
					Bold:      true,
					PadH:      th.Pad,
					PadV:      th.PadSmall,
				}
				return b.Layout(gtx, th)
			}),
		)
	}

	if s.dayErr == "" {
		return rowWidget(gtx)
	}
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(rowWidget),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return widget.ErrorText(gtx, th, s.dayErr)
		}),
	)
}

func (s *LogsScreen) controlsRow(gtx layout.Context) layout.Dimensions {
	th := s.th
	return layout.Inset{Top: th.Pad, Bottom: th.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		b := &widget.Button{
			Clickable: &s.addBtn,
			Text:      "Add Log",
			TextSize:  th.TextButtonLarge,
			Bold:      true,
			PadH:      th.Gap,
			PadV:      th.Pad,
		}
		return b.Layout(gtx, th)
	})
}

func (s *LogsScreen) logsArea(gtx layout.Context) layout.Dimensions {
	th := s.th

	areaW := gtx.Constraints.Max.X - gtx.Dp(64)
	if maxW := gtx.Dp(th.LogsAreaMaxWidth); areaW > maxW {
		areaW = maxW
	}
	if areaW < 0 {
		areaW = 0
	}

	cgtx := gtx
	cgtx.Constraints.Min.X = areaW
	cgtx.Constraints.Max.X = areaW

	return layout.Background{}.Layout(cgtx,
		func(gtx layout.Context) layout.Dimensions {
			w, h := gtx.Constraints.Min.X, gtx.Constraints.Min.Y
			defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, th.AreaBorder)
			bp := gtx.Dp(th.BorderPx)
			defer op.Offset(image.Pt(bp, bp)).Push(gtx.Ops).Pop()
			defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w-2*bp, h-2*bp)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, th.Bg)
			return layout.Dimensions{Size: image.Pt(w, h)}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top:    th.PadSmall,
				Bottom: th.PadSmall,
				Left:   th.Pad,
				Right:  th.Pad,
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.logsContent(gtx)
			})
		},
	)
}

func (s *LogsScreen) logsContent(gtx layout.Context) layout.Dimensions {
	st := s.state
	th := s.th

	if len(st.Logs) == 0 {
		return layout.Inset{Top: th.Gap, Bottom: th.Gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := th.Label(th.TextBody, "No logs entered for this day")
			l.Alignment = text.Middle
			return l.Layout(gtx)
		})
	}

	children := []layout.FlexChild{}
	for i, entry := range st.Logs {
		idx := i
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.logEntry(gtx, idx, entry)
		}))
	}
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (s *LogsScreen) logEntry(gtx layout.Context, idx int, entry service.UserFoodLog) layout.Dimensions {
	st := s.state
	th := s.th

	children := []layout.FlexChild{}
	if idx > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return dashedSeparator(gtx, th)
		}))
	}

	infoLines := []layout.FlexChild{}
	if st.TopMetric != nil {
		val := entry.Metrics[st.TopMetric.Key]
		infoLines = append(infoLines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return th.BoldLabel(th.TextSubhead, fmt.Sprintf("%.0f %s", val, st.TopMetric.Label)).Layout(gtx)
		}))
	}
	nameTime := fmt.Sprintf("%s - %s", entry.TimeStart.Format("15:04:05"), entry.Name)
	infoLines = append(infoLines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return th.BoldLabel(th.TextSmall, nameTime).Layout(gtx)
	}))

	row := layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Pad, Bottom: th.Pad, Right: th.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, infoLines...)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Pad, Right: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				b := &widget.Button{
					Clickable: s.editBtnFor(entry.ID),
					Text:      "Edit",
					TextSize:  th.TextButton,
					Bold:      true,
					PadH:      th.PadSmall,
					PadV:      th.PadSmall,
				}
				return b.Layout(gtx, th)
			})
		}),
	)
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return row
	}))

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (s *LogsScreen) editBtnFor(id string) *gwidget.Clickable {
	btn, ok := s.editBtns[id]
	if !ok {
		btn = &gwidget.Clickable{}
		s.editBtns[id] = btn
	}
	return btn
}

func dashedSeparator(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	w := gtx.Constraints.Max.X
	h := gtx.Dp(unit.Dp(2))
	dash, gap := gtx.Dp(unit.Dp(8)), gtx.Dp(unit.Dp(6))
	for x := 0; x+dash <= w; x += dash + gap {
		off := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cl := clip.Rect{Max: image.Pt(dash, h)}.Push(gtx.Ops)
		paint.Fill(gtx.Ops, th.Separator)
		cl.Pop()
		off.Pop()
	}
	return layout.Dimensions{Size: image.Pt(w, h)}
}
