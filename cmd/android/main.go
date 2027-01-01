package main

import (
	"context"
	"image"
	"log"
	"os"
	"path/filepath"
	"runtime"

	gioapp "gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/openhealthsuite/diary/cmd/android/app"
	"github.com/openhealthsuite/diary/cmd/android/app/export"
	"github.com/openhealthsuite/diary/cmd/android/app/service"
	"github.com/openhealthsuite/diary/cmd/android/app/sync"
	"github.com/openhealthsuite/diary/cmd/android/screen"
	"github.com/openhealthsuite/diary/cmd/android/theme"
	"github.com/openhealthsuite/diary/cmd/android/widget"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/storage"
)

func main() {
	go func() {
		window := new(gioapp.Window)
		err := run(window)
		if err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	gioapp.Main()
}

func run(window *gioapp.Window) error {
	dbPath, idPath, serverCfgPath, err := dataPaths()
	if err != nil {
		return err
	}
	if runtime.GOOS == "android" {
		os.Setenv("TMPDIR", filepath.Dir(dbPath))
	}

	stg, err := storage.NewStorage(&config.ServerConfiguration{SqliteFile: dbPath})
	if err != nil {
		return err
	}

	svc, err := service.NewWithStorage(stg)
	if err != nil {
		return err
	}

	userID, err := app.LoadOrCreateIdentity(idPath)
	if err != nil {
		return err
	}

	srvCfg, err := app.LoadServerConfig(serverCfgPath)
	if err != nil {
		return err
	}

	syncer, err := sync.New(stg, userID, window.Invalidate)
	if err != nil {
		return err
	}

	state, err := app.New(userID, sync.NewOutboxService(svc, syncer.Outbox(), syncer.Kick, syncer.RequestBandReconcile), serverCfgPath, srvCfg)
	if err != nil {
		return err
	}
	state.SetSyncSource(syncer)
	state.OnServerConfigSaved = func(cfg app.ServerConfig) {
		syncer.Configure(cfg.URL, cfg.KeyID, cfg.Secret)
	}
	syncer.Configure(srvCfg.URL, srvCfg.KeyID, srvCfg.Secret)
	syncer.Start(context.Background())

	exporter, err := export.New(stg, dbPath, userID, export.DefaultSink())
	if err != nil {
		return err
	}
	state.SetExporter(exporter)
	state.SetInvalidate(window.Invalidate)

	th := theme.New()
	logsScr := screen.NewLogsScreen(state, th)
	configScr := screen.NewConfigScreen(state, th)
	navLogs := &widget.NavButton{Text: "Logs"}
	navConfig := &widget.NavButton{Text: "Config"}

	var ops op.Ops
	for {
		switch e := window.Event().(type) {
		case gioapp.DestroyEvent:
			return e.Err
		case gioapp.FrameEvent:
			gtx := gioapp.NewContext(&ops, e)
			render(gtx, th, state, logsScr, configScr, navLogs, navConfig)
			e.Frame(gtx.Ops)
		}
	}
}

func render(gtx layout.Context, th *theme.Theme, state *app.State, logsScr *screen.LogsScreen, configScr *screen.ConfigScreen, navLogs, navConfig *widget.NavButton) {
	defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, th.Bg)

	state.PollSync()

	logsScr.HandleEvents(gtx)
	configScr.HandleEvents(gtx)

	navLogsClicked := navLogs.Clickable.Clicked(gtx)
	navConfigClicked := navConfig.Clickable.Clicked(gtx)
	interactive := state.Modal == app.ModalNone
	if interactive {
		if navLogsClicked {
			state.SetPage(app.PageLogs)
		}
		if navConfigClicked {
			state.SetPage(app.PageConfig)
			state.TapConfigButton(gtx.Now)
		}
	}

	layout.Stack{Alignment: layout.Center}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return widget.SyncDot(gtx, th, state.SyncPending || state.SyncInFlight)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					switch state.Page {
					case app.PageConfig:
						return configScr.Layout(gtx)
					default:
						return logsScr.Layout(gtx)
					}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.PadSmall, Bottom: th.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return widget.NavBar(gtx, th, []*widget.NavButton{navLogs, navConfig}, int(state.Page))
					})
				}),
			)
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if state.Modal != app.ModalNone && state.Page == app.PageLogs {
				return logsScr.LayoutModal(gtx)
			}
			return layout.Dimensions{}
		}),
	)
}

func dataPaths() (string, string, string, error) {
	if runtime.GOOS == "android" {
		dir, err := gioapp.DataDir()
		if err != nil {
			return "", "", "", err
		}
		return filepath.Join(dir, "diary.sqlite"),
			filepath.Join(dir, "identity"),
			filepath.Join(dir, "server-config"),
			nil
	}
	return ".android.sqlite", ".android-identity", ".android-server-config", nil
}
