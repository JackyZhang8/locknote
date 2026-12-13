package main

import "testing"

func TestDiagnostics(t *testing.T) {
	var log diagnosticLog
	log.record("/private/note-title", false)
	if len(log.list()) != 0 {
		t.Fatal("unexpected free text")
	}
	log.record("health", false)
	for range 50 {
		log.record("daily", true)
	}
	events := log.list()
	if len(events) != 50 || events[0].Action != "daily" || !events[0].OK {
		t.Fatal(events)
	}
	log.clear()
	if len(log.list()) != 0 || events[0].Action != "daily" {
		t.Fatal("invalid snapshot")
	}
}
