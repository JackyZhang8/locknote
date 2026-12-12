package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var queryAwakeTime = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryUnbiasedInterruptTime")

func suspendedTime() (time.Duration, bool) {
	var ticks uint64
	if queryAwakeTime.Find() != nil {
		return 0, false
	}
	ok, _, _ := queryAwakeTime.Call(uintptr(unsafe.Pointer(&ticks)))
	return windows.DurationSinceBoot() - time.Duration(ticks)*100*time.Nanosecond, ok != 0
}
