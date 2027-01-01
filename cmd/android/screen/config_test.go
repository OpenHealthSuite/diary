package screen

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/openhealthsuite/diary/cmd/android/app"
	"github.com/openhealthsuite/diary/cmd/android/app/service"
	"github.com/openhealthsuite/diary/cmd/android/theme"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testLayoutGtx() layout.Context {
	gtx := layout.Context{
		Ops:    &op.Ops{},
		Now:    time.Now(),
		Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2},
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(800, 1<<20)}
	return gtx
}

func Test_ConfigScreen_HidesServerPanelUntilUnlocked(t *testing.T) {
	dir := t.TempDir()
	svc, err := service.New(filepath.Join(dir, "diary.sqlite"))
	require.NoError(t, err)
	st, err := app.New("test-user", svc, filepath.Join(dir, "server-config"), app.ServerConfig{})
	require.NoError(t, err)

	scr := NewConfigScreen(st, theme.New())
	require.False(t, st.ApiPanelUnlocked)

	locked := scr.Layout(testLayoutGtx())

	st.ApiPanelUnlocked = true
	unlocked := scr.Layout(testLayoutGtx())

	assert.Greater(t, unlocked.Size.Y, locked.Size.Y, "unlocked config screen should show the server panel")
}
