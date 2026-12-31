package widget

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/openhealthsuite/diary/cmd/android/theme"
)

func SyncDot(gtx layout.Context, th *theme.Theme, lit bool) layout.Dimensions {
	height := gtx.Dp(unit.Dp(16))
	width := gtx.Constraints.Max.X

	if lit {
		diameter := gtx.Dp(unit.Dp(8))
		x := width - diameter - gtx.Dp(th.Pad)
		y := (height - diameter) / 2
		defer clip.Ellipse{Min: image.Pt(x, y), Max: image.Pt(x+diameter, y+diameter)}.Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, th.SyncDotColor)
	}

	return layout.Dimensions{Size: image.Pt(width, height)}
}
