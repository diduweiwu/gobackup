//go:build !capture

package main

import "github.com/egoist/mygo"

// windowTweak changes the window the app is about to open: nothing to change.
func windowTweak(*mygo.WindowOptions) {}

// afterWindow runs, in the app, once its window is open: nothing more to do.
func afterWindow(*app) {}
