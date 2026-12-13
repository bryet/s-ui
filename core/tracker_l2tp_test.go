package core

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

func TestTrackerDrainsThenReclaimsHistoricalUserAndTag(t *testing.T) {
	tracker := NewSessionTracker()
	session, reads, _ := tracker.newSession(adapter.InboundContext{Inbound: "old-l2tp", User: "old-user"}, nil, nil, "tcp")
	for _, counter := range reads {
		counter.Add(123)
	}
	tracker.leave(session)
	tracker.leave(session) // closing twice cannot decrement twice
	stats := tracker.GetStats()
	if len(*stats) != 2 {
		t.Fatalf("final traffic lost: %v", stats)
	}
	if len(tracker.users) != 0 || len(tracker.inbounds) != 0 {
		t.Fatal("historical counter retained")
	}
	if len(*tracker.GetStats()) != 0 {
		t.Fatal("traffic drained twice")
	}
}

func TestTrackerKeepsActiveCounterAcrossStatsDrains(t *testing.T) {
	tracker := NewSessionTracker()
	session, reads, _ := tracker.newSession(adapter.InboundContext{Inbound: "l2tp", User: "alice"}, nil, nil, "tcp")
	tracker.GetStats()
	if len(tracker.users) != 1 {
		t.Fatal("live counter removed")
	}
	for _, counter := range reads {
		counter.Add(7)
	}
	tracker.leave(session)
	if len(*tracker.GetStats()) != 2 {
		t.Fatal("active traffic detached")
	}
}
