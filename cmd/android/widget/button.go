package widget

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/openhealthsuite/diary/cmd/android/theme"
)

type Button struct {
	Clickable *widget.Clickable
	Text      string
	TextSize  unit.Sp
	Bold      bool
	PadH      unit.Dp
	PadV      unit.Dp
}

func (b *Button) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return b.Clickable.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				bg := th.ButtonBg
				if b.Clickable.Hovered() {
					bg = th.ButtonBgHover
				}
				defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(th.RadiusSmall)).Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, bg)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{
					Top:    b.PadV,
					Bottom: b.PadV,
					Left:   b.PadH,
					Right:  b.PadH,
				}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if b.Bold {
						return th.BoldLabel(b.TextSize, b.Text).Layout(gtx)
					}
					return th.Label(b.TextSize, b.Text).Layout(gtx)
				})
			},
		)
	})
}
