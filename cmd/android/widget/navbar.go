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

type NavButton struct {
	Clickable widget.Clickable
	Text      string
}

func NavBar(gtx layout.Context, th *theme.Theme, buttons []*NavButton, active int) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(buttons))
	for i, b := range buttons {
		idx := i
		btn := b
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return navButton(gtx, th, btn, idx == active)
		}))
	}
	cgtx := gtx
	cgtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceBetween}.Layout(cgtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{
				Axis:      layout.Horizontal,
				Alignment: layout.Middle,
				Gap:       gtx.Dp(th.Gap * 2),
			}.Layout(gtx, children...)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{}
		}),
	)
}

func navButton(gtx layout.Context, th *theme.Theme, b *NavButton, active bool) layout.Dimensions {
	return b.Clickable.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		minW := gtx.Dp(th.NavMinWidth)
		pad := layout.Inset{Top: th.Pad, Bottom: th.Pad, Left: th.Pad, Right: th.Pad}
		macro := op.Record(gtx.Ops)
		content := pad.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return th.Label(th.TextSmall, b.Text).Layout(gtx)
		})
		call := macro.Stop()

		w := content.Size.X
		if w < minW {
			w = minW
		}
		h := content.Size.Y

		bg, border := th.NavBg, th.NavBorder
		if active {
			bg, border = th.NavActiveBg, th.NavActiveBorder
		}
		defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, border)
		bp := gtx.Dp(th.BorderPx)
		defer op.Offset(image.Pt(bp, bp)).Push(gtx.Ops).Pop()
		defer clip.UniformRRect(image.Rectangle{Max: image.Pt(w-2*bp, h-2*bp)}, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, bg)

		off := op.Offset(image.Pt((w-content.Size.X)/2, 0)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()

		return layout.Dimensions{Size: image.Pt(w, h)}
	})
}
