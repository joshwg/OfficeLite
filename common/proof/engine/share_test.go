//go:build !js

package engine

import (
	"sync"
	"testing"
	"time"
)

// TestForegroundFirst: background work does not start while foreground
// work is waiting or running, and starts once it is done; foreground
// work waits only for the background step already running.
func TestForegroundFirst(t *testing.T) {
	var mu sync.Mutex
	var order []string
	note := func(s string) { mu.Lock(); order = append(order, s); mu.Unlock() }

	bgRunning := make(chan struct{})
	bgRelease := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // a background step already running
		defer wg.Done()
		background(func() {
			close(bgRunning)
			<-bgRelease
			note("bg1")
		})
	}()
	<-bgRunning
	fgStarted := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		close(fgStarted)
		Foreground(func() {
			time.Sleep(20 * time.Millisecond)
			note("fg")
		})
	}()
	<-fgStarted
	for sched.fg.Load() == 0 { // foreground is waiting now
		time.Sleep(time.Millisecond)
	}
	wg.Add(1)
	go func() { // a background step asked for while foreground waits
		defer wg.Done()
		background(func() { note("bg2") })
	}()
	time.Sleep(10 * time.Millisecond)
	close(bgRelease)
	wg.Wait()
	if len(order) != 3 || order[0] != "bg1" || order[1] != "fg" || order[2] != "bg2" {
		t.Errorf("order %v, want [bg1 fg bg2]", order)
	}
}
