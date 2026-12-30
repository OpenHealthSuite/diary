package widget

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

type ScrollView struct {
	scroll   gesture.Scroll
	off      int
	contentH int
}

func (v *ScrollView) Layout(gtx layout.Context, content layout.Widget) layout.Dimensions {
	v.scroll.Add(gtx.Ops)

	visibleW, visibleH := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	maxOff := v.contentH - visibleH
	if maxOff < 0 {
		maxOff = 0
	}
	if v.off > maxOff {
		v.off = maxOff
	}
	dy := v.scroll.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical,
		pointer.ScrollRange{}, pointer.ScrollRange{Min: -v.off, Max: maxOff - v.off})
	v.off += dy
	if v.off < 0 {
		v.off = 0
	}

	defer clip.Rect{Max: image.Pt(visibleW, visibleH)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(0, -v.off)).Push(gtx.Ops).Pop()

	cgtx := gtx
	cgtx.Constraints.Min.Y = 0
	cgtx.Constraints.Max.Y = 1 << 24
	dims := content(cgtx)
	v.contentH = dims.Size.Y

	shown := dims.Size.Y
	if shown > visibleH {
		shown = visibleH
	}
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(dims.Size.X, shown))}
}
