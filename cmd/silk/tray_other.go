//go:build !windows

package main

func startTray(onOpen, onQuit func()) {}

func showTray(on bool) {}

func setTrayTip(tip string) {}

func stopTray() {}
