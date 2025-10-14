package main

import (
	"log"
	"math"
	"runtime"
	"time"
)

// SupervisedGoroutine runs a function in a goroutine with automatic restart on crash/exit
// Uses exponential backoff up to maxDelay, retries forever
func SupervisedGoroutine(name string, fn func(), maxDelay time.Duration) {
	go func() {
		attempt := 0

		for {
			// Calculate backoff delay (exponential: 1s, 2s, 4s, 8s, 16s, 32s... up to maxDelay)
			delay := time.Duration(math.Pow(2, float64(attempt))) * time.Second
			if delay > maxDelay {
				delay = maxDelay
			}

			// Wait before (re)starting if this isn't the first attempt
			if attempt > 0 {
				log.Printf("%s crashed/exited, restarting in %v (attempt %d)...", name, delay, attempt+1)
				time.Sleep(delay)
			}

			// Track when goroutine started
			startTime := time.Now()

			// Run the supervised function with panic recovery
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("%s CRASHED with panic: %v", name, r)
						// Log stack trace
						buf := make([]byte, 4096)
						n := runtime.Stack(buf, false)
						log.Printf("%s stack trace:\n%s", name, buf[:n])
					}
				}()

				// Run the actual function
				fn()

				// If we get here, function exited normally (shouldn't happen for infinite loops)
				log.Printf("%s exited normally (unexpected)", name)
			}()

			// If goroutine ran for more than 5 minutes, reset backoff counter
			// (assume it was stable and any new crash is independent)
			uptime := time.Since(startTime)
			if uptime > 5*time.Minute {
				log.Printf("%s ran successfully for %v, resetting backoff", name, uptime.Round(time.Second))
				attempt = 0
			} else {
				// Increment attempt counter for backoff
				attempt++
			}
		}
	}()
}
