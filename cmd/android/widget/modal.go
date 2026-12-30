package widget

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/openhealthsuite/diary/cmd/android/theme"
)

type Modal struct {
	Close widget.Clickable
}

func Lightbox(gtx layout.Context, th *theme.Theme, m *Modal, content layout.Widget) layout.Dimensions {
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, th.Lightbox)

	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	cgtx.Constraints.Max.X = gtx.Constraints.Max.X * 9 / 10
	cgtx.Constraints.Max.Y = gtx.Constraints.Max.Y * 8 / 10

	macro := op.Record(gtx.Ops)
	dims := layout.Inset{
		Top:    th.Gap,
		Bottom: th.Gap,
		Left:   th.Gap,
		Right:  th.Gap,
	}.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
		return dialog(gtx, th, m, content)
	})
	call := macro.Stop()

	off := op.Offset(image.Pt(
		(gtx.Constraints.Max.X-dims.Size.X)/2,
		(gtx.Constraints.Max.Y-dims.Size.Y)/2,
	)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()

	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func dialog(gtx layout.Context, th *theme.Theme, m *Modal, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, th.DialogBg)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return content(gtx)
		},
	)
}
