//go:build !js && !windows

package engine

// checkRuntime: only Windows has a runtime to check (runtime.go).
func checkRuntime() error { return nil }
