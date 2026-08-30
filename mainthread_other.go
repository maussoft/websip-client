//go:build !darwin

package main

// onMainThread runs f where it stands. Neither tray here cares which thread
// registers the icon: the Windows one starts a message loop in a goroutine of
// its own, and the Linux one is a DBus object with no thread affinity at all.
// Only AppKit insists, which is why the darwin file exists.
func onMainThread(f func()) { f() }
