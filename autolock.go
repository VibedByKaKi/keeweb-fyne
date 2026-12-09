package main

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
)

// idleChoices are the minutes of the Auto lock setting, as KeeWeb offers them. 0 is no auto lock.
var idleChoices = []int{0, 5, 10, 15, 30, 60, 180, 360, 720, 1440}

func idleLabel(minutes int) string {
	switch {
	case minutes <= 0:
		return "Don't auto-lock"
	case minutes == 60:
		return "In an hour"
	case minutes == 1440:
		return "In a day"
	case minutes > 60:
		return fmt.Sprintf("In %d hours", minutes/60)
	}
	return fmt.Sprintf("In %d minutes", minutes)
}

// activityHook notes that the user did something. The widgets call it on taps, mouse moves and typing.
var activityHook func()

func markActive() {
	if activityHook != nil {
		activityHook()
	}
}

// watchAutoLock locks the files after the idle time of the Auto lock setting and, on a phone, when the app leaves the
// foreground if that is set.
func (a *App) watchAutoLock() {
	a.lastAction.Store(time.Now().UnixNano())
	activityHook = func() { a.lastAction.Store(time.Now().UnixNano()) }
	go func() {
		for range time.Tick(30 * time.Second) {
			fyne.Do(a.checkIdle)
		}
	}()
	a.fa.Lifecycle().SetOnExitedForeground(func() {
		if a.fa.Preferences().Bool("lockOnMinimize") && fyne.CurrentDevice().IsMobile() {
			fyne.Do(a.lock)
		}
	})
	a.fa.Lifecycle().SetOnEnteredForeground(func() { fyne.Do(a.checkIdle) })
}

// checkIdle locks when the user has been away longer than the setting. A dialog that is open keeps the app unlocked.
func (a *App) checkIdle() {
	minutes := a.fa.Preferences().IntWithFallback("idleMinutes", 15)
	if minutes <= 0 || !a.hasVaults() || len(a.win.Canvas().Overlays().List()) > 0 {
		return
	}
	if time.Since(time.Unix(0, a.lastAction.Load())) > time.Duration(minutes)*time.Minute {
		a.lastAction.Store(time.Now().UnixNano())
		a.lock()
	}
}
