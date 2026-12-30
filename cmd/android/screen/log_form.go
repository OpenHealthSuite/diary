package screen

import (
	"context"
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	gwidget "gioui.org/widget"

	"github.com/openhealthsuite/diary/cmd/android/app"
	"github.com/openhealthsuite/diary/cmd/android/theme"
	"github.com/openhealthsuite/diary/cmd/android/widget"
)

type LogForm struct {
	state *app.State
	th    *theme.Theme

	dateEd     gwidget.Editor
	timeEd     gwidget.Editor
	nameEd     gwidget.Editor
	durationEd gwidget.Editor
	metricEds  map[string]*gwidget.Editor

	submitBtn gwidget.Clickable
	deleteBtn gwidget.Clickable
	modal     widget.Modal

	formScroll widget.ScrollView

	deleteArmed bool
	lastModal   app.Modal
	lastEditID  string
}

func NewLogForm(state *app.State, th *theme.Theme) *LogForm {
	f := &LogForm{
		state:     state,
		th:        th,
		metricEds: map[string]*gwidget.Editor{},
	}
	f.dateEd.SingleLine = true
	f.timeEd.SingleLine = true
	f.nameEd.SingleLine = true
	f.durationEd.SingleLine = true
	f.durationEd.InputHint = key.HintNumeric
	return f
}

func (f *LogForm) Layout(gtx layout.Context) layout.Dimensions {
	if f.state.Modal == app.ModalNone {
		return layout.Dimensions{}
	}

	return widget.Lightbox(gtx, f.th, &f.modal, func(gtx layout.Context) layout.Dimensions {
		return f.formColumn(gtx)
	})
}

func (f *LogForm) drainAndHandle(gtx layout.Context) {
	st := f.state

	f.syncSeed()
	if st.Modal == app.ModalNone {
		return
	}

	closeClicked := f.modal.Close.Clicked(gtx)
	submitClicked := f.submitBtn.Clicked(gtx)
	deleteClicked := f.deleteBtn.Clicked(gtx)

	if closeClicked {
		st.CloseModal()
		f.deleteArmed = false
	}
	if submitClicked {
		_ = st.SubmitLogForm(context.Background(), f.collect())
		f.deleteArmed = false
	}
	if deleteClicked {
		if f.deleteArmed {
			_ = st.DeleteLog(context.Background(), st.EditLogID)
			f.deleteArmed = false
		} else {
			f.deleteArmed = true
		}
	}

	f.syncSeed()
}

func (f *LogForm) syncSeed() {
	st := f.state
	if st.Modal != f.lastModal || (st.Modal == app.ModalEditLog && st.EditLogID != f.lastEditID) {
		f.seed()
	}
}

func (f *LogForm) seed() {
	st := f.state
	f.lastModal = st.Modal
	f.lastEditID = st.EditLogID
	f.deleteArmed = false

	var data app.LogFormData
	if st.Modal == app.ModalEditLog {
		seed, err := st.EditLogSeed(st.EditLogID)
		if err != nil {
			st.CloseModal()
			return
		}
		data = seed
	} else {
		data = st.AddLogSeed()
	}

	f.dateEd.SetText(data.Date)
	f.timeEd.SetText(data.Time)
	f.nameEd.SetText(data.Name)
	f.durationEd.SetText(data.Duration)

	for k := range f.metricEds {
		if _, ok := data.Metrics[k]; !ok {
			delete(f.metricEds, k)
		}
	}
	for k, v := range data.Metrics {
		ed, ok := f.metricEds[k]
		if !ok {
			ed = &gwidget.Editor{}
			ed.SingleLine = true
			ed.InputHint = key.HintNumeric
			f.metricEds[k] = ed
		}
		ed.SetText(v)
	}
}

func (f *LogForm) collect() app.LogFormData {
	data := app.LogFormData{
		Date:     f.dateEd.Text(),
		Time:     f.timeEd.Text(),
		Name:     f.nameEd.Text(),
		Duration: f.durationEd.Text(),
		Metrics:  map[string]string{},
	}
	for k, ed := range f.metricEds {
		data.Metrics[k] = ed.Text()
	}
	return data
}

func (f *LogForm) formColumn(gtx layout.Context) layout.Dimensions {
	st := f.state
	th := f.th

	return f.formScroll.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{
			Top:    th.PadSmall,
			Bottom: th.Pad,
			Left:   th.Pad,
			Right:  th.Pad,
		}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				macro := op.Record(gtx.Ops)
				labelDims := layout.Inset{
					Top:    th.PadSmall,
					Bottom: th.PadSmall,
					Left:   th.Pad,
					Right:  th.Pad,
				}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return th.Label(th.TextButton, "Close").Layout(gtx)
				})
				call := macro.Stop()
				w := gtx.Constraints.Max.X
				bg := th.ButtonBg
				if f.modal.Close.Hovered() {
					bg = th.ButtonBgHover
				}
				return f.modal.Close.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					off := op.Offset(image.Pt(w-labelDims.Size.X, 0)).Push(gtx.Ops)
					defer clip.UniformRRect(image.Rectangle{Max: labelDims.Size}, gtx.Dp(th.RadiusSmall)).Push(gtx.Ops).Pop()
					paint.Fill(gtx.Ops, bg)
					call.Add(gtx.Ops)
					off.Pop()
					return layout.Dimensions{Size: image.Pt(w, labelDims.Size.Y)}
				})
			}))
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.labeledField(gtx, "Log Day", &f.dateEd, st.FormErrors["date"], "")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.labeledField(gtx, "Log Time", &f.timeEd, st.FormErrors["time"], "")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.labeledField(gtx, "", &f.nameEd, st.FormErrors["name"], "Log Name")
				}),
			)
			for _, k := range st.MetricKeys() {
				k := k
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ed, ok := f.metricEds[k]
					if !ok {
						return layout.Dimensions{}
					}
					return f.leftRightField(gtx, st.MetricConfig[k].Label, ed, st.FormErrors["metric_"+k])
				}))
			}
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return f.leftRightField(gtx, "Duration (minutes)", &f.durationEd, st.FormErrors["duration"])
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.Gap * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						b := &widget.Button{
							Clickable: &f.submitBtn,
							Text:      "Submit",
							TextSize:  th.TextButton,
							PadH:      th.Gap * 2,
							PadV:      th.Pad,
						}
						return b.Layout(gtx, th)
					})
				}),
			)
			if st.Modal == app.ModalEditLog {
				deleteText := "Delete"
				if f.deleteArmed {
					deleteText = "Confirm delete?"
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						b := &widget.Button{
							Clickable: &f.deleteBtn,
							Text:      deleteText,
							TextSize:  th.TextButton,
							PadH:      th.Gap * 2,
							PadV:      th.Pad,
						}
						return b.Layout(gtx, th)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle, Gap: gtx.Dp(th.Pad)}.Layout(gtx, children...)
		})
	})
}

func (f *LogForm) labeledField(gtx layout.Context, label string, ed *gwidget.Editor, errMsg, hint string) layout.Dimensions {
	th := f.th

	children := []layout.FlexChild{}
	if label != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return th.Label(th.TextSmall, label).Layout(gtx)
		}))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cgtx := gtx
			cgtx.Constraints.Min.X = gtx.Constraints.Max.X
			return widget.Input(cgtx, th, ed, hint)
		}),
	)
	if errMsg != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return widget.ErrorText(gtx, th, errMsg)
		}))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.PadSmall)}.Layout(gtx, children...)
}

func (f *LogForm) leftRightField(gtx layout.Context, label string, ed *gwidget.Editor, errMsg string) layout.Dimensions {
	th := f.th

	rowWidget := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(0.45, func(gtx layout.Context) layout.Dimensions {
				return th.Label(th.TextSmall, label).Layout(gtx)
			}),
			layout.Flexed(0.55, func(gtx layout.Context) layout.Dimensions {
				cgtx := gtx
				cgtx.Constraints.Min.X = gtx.Constraints.Max.X
				return widget.Input(cgtx, th, ed, "")
			}),
		)
	}

	if errMsg == "" {
		return rowWidget(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(rowWidget),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return widget.ErrorText(gtx, th, errMsg)
		}),
	)
}
