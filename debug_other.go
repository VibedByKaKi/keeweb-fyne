//go:build !js

package main

func exposeDebug(*App) {}

func startLinkOverlay(*App) {}

func reloadPage() {}

func capsLockOn() bool { return false }
