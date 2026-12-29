package main

import (
	"bytes"
	_ "embed"
	"image"
	_ "image/png"
	"log"
	"os"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

//go:embed logo.png
var logoPNG []byte

const logoPX = 1024
const logoDP = 160

func main() {
	go func() {
		window := new(app.Window)
		err := run(window)
		if err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run(window *app.Window) error {
	theme := material.NewTheme()
	logo, err := loadLogo()
	if err != nil {
		return err
	}
	var ops op.Ops
	for {
		switch e := window.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{
					Axis:      layout.Vertical,
					Alignment: layout.Middle,
					Gap:       gtx.Dp(unit.Dp(16)),
				}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return widget.Image{Src: logo, Scale: float32(logoDP) / logoPX}.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return material.H1(theme, "Diary").Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return material.H3(theme, "Build in Progress").Layout(gtx)
					}),
				)
			})
			e.Frame(gtx.Ops)
		}
	}
}

func loadLogo() (paint.ImageOp, error) {
	img, _, err := image.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		return paint.ImageOp{}, err
	}
	return paint.NewImageOp(img), nil
}
