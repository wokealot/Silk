//go:build !windows

package main

func notify(title, body string) {}

func silkFocused() bool { return true }
