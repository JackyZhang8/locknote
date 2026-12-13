package main

import (
	"os"
	"sync"
	"time"
)

type Diagnostic struct {
	Action string `json:"action"`
	OK     bool   `json:"ok"`
	At     int64  `json:"at"`
}

type diagnosticLog struct {
	mu     sync.Mutex
	events []Diagnostic
}

func (log *diagnosticLog) record(action string, ok bool) {
	switch action {
	case "daily", "health", "createBackup", "restoreBackup", "importBackup":
	default:
		return
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	if len(log.events) == 50 {
		log.events = log.events[1:]
	}
	log.events = append(log.events, Diagnostic{action, ok, time.Now().UnixMilli()})
}

func (log *diagnosticLog) list() []Diagnostic {
	log.mu.Lock()
	defer log.mu.Unlock()
	return append([]Diagnostic{}, log.events...)
}

func (log *diagnosticLog) clear() {
	log.mu.Lock()
	defer log.mu.Unlock()
	log.events = nil
}

func (a *App) Diagnostics(clearLog bool) ([]Diagnostic, error) {
	vault, err := a.coreOrErr()
	if err != nil {
		return nil, err
	}
	if !vault.IsUnlocked() {
		return nil, os.ErrPermission
	}
	if clearLog {
		a.diagnostics.clear()
	}
	return a.diagnostics.list(), nil
}
