package main

import (
	"time"

	"golang.org/x/sys/unix"
)

func suspendedTime() (time.Duration, bool) {
	var elapsed, awake unix.Timespec
	if unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &elapsed) != nil || unix.ClockGettime(unix.CLOCK_UPTIME_RAW, &awake) != nil {
		return 0, false
	}
	return time.Duration(elapsed.Nano() - awake.Nano()), true
}
