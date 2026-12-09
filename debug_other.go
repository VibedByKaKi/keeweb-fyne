//go:build !js

package main

func exposeDebug(*App) {}

func startLinkOverlay(*App) {}

func debugLog(string) {}
