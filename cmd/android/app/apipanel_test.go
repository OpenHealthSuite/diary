package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tapBase() time.Time {
	return time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
}

func Test_State_TapConfigButton_UnlocksOnTwelfthTap(t *testing.T) {
	st := newTestState(t)
	require.False(t, st.ApiPanelUnlocked, "fresh state should be locked")

	base := tapBase()
	for i := 0; i < 11; i++ {
		st.TapConfigButton(base.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	require.False(t, st.ApiPanelUnlocked, "eleven taps should stay locked")

	st.TapConfigButton(base.Add(11 * 100 * time.Millisecond))
	assert.True(t, st.ApiPanelUnlocked, "twelve taps within the window should unlock")
}

func Test_State_TapConfigButton_TapsOutsideWindowDoNotCount(t *testing.T) {
	st := newTestState(t)
	base := tapBase()

	for i := 0; i < 11; i++ {
		st.TapConfigButton(base.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	st.TapConfigButton(base.Add(6 * time.Second))
	assert.False(t, st.ApiPanelUnlocked, "a tap after the window expired should not complete the sequence")
}

func Test_State_TapConfigButton_SpanJustOverWindowDoesNotUnlock(t *testing.T) {
	st := newTestState(t)
	base := tapBase()

	st.TapConfigButton(base)
	for i := 0; i < 11; i++ {
		st.TapConfigButton(base.Add(5*time.Second + time.Nanosecond))
	}
	assert.False(t, st.ApiPanelUnlocked, "twelve taps spanning just over five seconds should stay locked")
}

func Test_State_TapConfigButton_SpanExactlyWindowUnlocks(t *testing.T) {
	st := newTestState(t)
	base := tapBase()

	for i := 0; i < 10; i++ {
		st.TapConfigButton(base.Add(time.Duration(i) * 500 * time.Millisecond))
	}
	st.TapConfigButton(base.Add(5 * time.Second))
	st.TapConfigButton(base.Add(5 * time.Second))
	assert.True(t, st.ApiPanelUnlocked, "twelve taps spanning exactly five seconds should unlock")
}

func Test_State_TapConfigButton_SlowTapsNeverUnlock(t *testing.T) {
	st := newTestState(t)
	base := tapBase()

	for i := 0; i < 12; i++ {
		st.TapConfigButton(base.Add(time.Duration(i) * 4900 * time.Millisecond))
	}
	assert.False(t, st.ApiPanelUnlocked, "twelve taps spread over a minute should stay locked")
}

func Test_State_TapConfigButton_AfterUnlockIsNoop(t *testing.T) {
	st := newTestState(t)
	base := tapBase()

	for i := 0; i < 12; i++ {
		st.TapConfigButton(base.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	require.True(t, st.ApiPanelUnlocked)

	st.TapConfigButton(base.Add(time.Hour))
	assert.True(t, st.ApiPanelUnlocked, "taps after unlocking should change nothing")
}
