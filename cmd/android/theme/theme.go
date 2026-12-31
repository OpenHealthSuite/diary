package theme

import (
	"image/color"

	"gioui.org/font"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

type Theme struct {
	Mat *material.Theme

	Bg              color.NRGBA
	Fg              color.NRGBA
	ButtonBg        color.NRGBA
	ButtonBgHover   color.NRGBA
	InputBg         color.NRGBA
	InputBorder     color.NRGBA
	HintColor       color.NRGBA
	SelectionColor  color.NRGBA
	ErrorColor      color.NRGBA
	NavBg           color.NRGBA
	NavBorder       color.NRGBA
	NavActiveBg     color.NRGBA
	NavActiveBorder color.NRGBA
	Lightbox        color.NRGBA
	DialogBg        color.NRGBA
	AreaBorder      color.NRGBA
	Separator       color.NRGBA
	SyncDotColor    color.NRGBA

	Pad         unit.Dp
	PadSmall    unit.Dp
	Gap         unit.Dp
	Radius      unit.Dp
	RadiusSmall unit.Dp
	BorderPx    unit.Dp

	TextHeading     unit.Sp
	TextSubhead     unit.Sp
	TextBody        unit.Sp
	TextSmall       unit.Sp
	TextError       unit.Sp
	TextButton      unit.Sp
	TextButtonLarge unit.Sp

	NavMinWidth      unit.Dp
	LogsAreaMaxWidth unit.Dp
}

func New() *Theme {
	mat := material.NewTheme()
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	ink := color.NRGBA{R: 0x24, G: 0x24, B: 0x24, A: 0xff}
	mat.Palette.Bg = white
	mat.Palette.Fg = ink
	mat.Palette.ContrastBg = ink
	mat.Palette.ContrastFg = white
	mat.TextSize = 14

	return &Theme{
		Mat:              mat,
		Bg:               white,
		Fg:               ink,
		ButtonBg:         color.NRGBA{A: 51},
		ButtonBgHover:    color.NRGBA{A: 77},
		InputBg:          color.NRGBA{A: 13},
		InputBorder:      color.NRGBA{A: 255},
		HintColor:        color.NRGBA{A: 90},
		SelectionColor:   color.NRGBA{R: 0x24, G: 0x24, B: 0x24, A: 40},
		ErrorColor:       color.NRGBA{R: 0xcc, A: 0xff},
		NavBg:            white,
		NavBorder:        color.NRGBA{R: 0x22, G: 0x22, B: 0x22, A: 0xff},
		NavActiveBg:      color.NRGBA{R: 0xcc, G: 0xcc, B: 0xcc, A: 0xff},
		NavActiveBorder:  color.NRGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff},
		Lightbox:         color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 204},
		DialogBg:         white,
		AreaBorder:       color.NRGBA{A: 51},
		Separator:        color.NRGBA{A: 26},
		SyncDotColor:     color.NRGBA{R: 0x99, G: 0x99, B: 0x99, A: 0xff},
		Pad:              8,
		PadSmall:         4,
		Gap:              16,
		Radius:           16,
		RadiusSmall:      8,
		BorderPx:         1,
		TextHeading:      24,
		TextSubhead:      18,
		TextBody:         14,
		TextSmall:        13,
		TextError:        11,
		TextButton:       14,
		TextButtonLarge:  16,
		NavMinWidth:      80,
		LogsAreaMaxWidth: 560,
	}
}

func (t *Theme) Label(size unit.Sp, txt string) material.LabelStyle {
	l := material.Label(t.Mat, size, txt)
	l.Color = t.Fg
	return l
}

func (t *Theme) BoldLabel(size unit.Sp, txt string) material.LabelStyle {
	l := t.Label(size, txt)
	l.Font.Weight = font.Bold
	return l
}
