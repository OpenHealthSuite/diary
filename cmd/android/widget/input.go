package widget

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/openhealthsuite/diary/cmd/android/theme"
)

func Input(gtx layout.Context, th *theme.Theme, ed *widget.Editor, hint string) layout.Dimensions {
	es := material.Editor(th.Mat, ed, hint)
	es.Color = th.Fg
	es.HintColor = th.HintColor
	es.SelectionColor = th.SelectionColor
	es.TextSize = th.TextBody

	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			w, h := gtx.Constraints.Min.X, gtx.Constraints.Min.Y
			defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, th.InputBg)
			bp := gtx.Dp(th.BorderPx)
			defer op.Offset(image.Pt(0, h-bp)).Push(gtx.Ops).Pop()
			defer clip.Rect{Max: image.Pt(w, bp)}.Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, th.InputBorder)
			return layout.Dimensions{Size: image.Pt(w, h)}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top:    th.Pad,
				Bottom: th.Pad,
				Left:   th.Pad,
				Right:  th.Pad,
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return es.Layout(gtx)
			})
		},
	)
}

func ErrorText(gtx layout.Context, th *theme.Theme, msg string) layout.Dimensions {
	l := material.Label(th.Mat, th.TextError, msg)
	l.Color = th.ErrorColor
	return l.Layout(gtx)
}
