package l2tp

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// Legacy synthetic allocation tests explicitly establish an account snapshot;
// production must never admit version zero as an authentication shortcut.
func assignTestIP(c *serverCall, user string) (net.IP, error) {
	s := c.control.srv
	s.usersMu.Lock()
	s.ensureUsersLocked()
	if _, ok := s.accounts[user]; !ok {
		s.userVersion++
		s.accounts[user] = accountSnapshot{"test-password", s.userVersion}
	}
	s.usersMu.Unlock()
	c.authenticate(user)
	return c.assignIP(user)
}

func TestChangedAccountsRevokeOnlyTheirCallsAndProofs(t *testing.T) {
	s, peer, policy := concurrentServerFixture(t)
	s.UpdateUsers(map[string]string{"alice": "old", "bob": "stable"})
	control := newConcurrentControl(t, s, peer, policy, 41000, 10)
	startConcurrentCall(control, 1)
	startConcurrentCall(control, 2)
	a, b := control.calls[1], control.calls[2]
	for _, entry := range []struct {
		call *serverCall
		user string
	}{{a, "alice"}, {b, "bob"}} {
		entry.call.authenticate(entry.user)
		if _, err := entry.call.assignIP(entry.user); err != nil {
			t.Fatal(err)
		}
	}
	bobVersion := b.authVersion
	control.provedPeers = map[*serverPeer]map[*serverCall]string{peer: {a: "alice", b: "bob"}}
	control.pendingCarrier = &carrierTransition{}
	s.UpdateUsers(map[string]string{"alice": "new", "bob": "stable"})
	if !a.draining || a.ready || b.draining || peer.closed {
		t.Fatal("revocation crossed account/SA boundary")
	}
	if b.authVersion != bobVersion {
		t.Fatal("unchanged account changed version")
	}
	if control.pendingCarrier != nil || control.provedPeers[peer][a] != "" {
		t.Fatal("stale carrier proof retained")
	}
}

func TestOldAuthenticationCannotAllocateAfterPasswordUpdate(t *testing.T) {
	s, peer, policy := concurrentServerFixture(t)
	s.UpdateUsers(map[string]string{"alice": "old"})
	control := newConcurrentControl(t, s, peer, policy, 41000, 10)
	startConcurrentCall(control, 1)
	c := control.calls[1]
	if password, ok := c.authenticate("alice"); !ok || password != "old" {
		t.Fatal("initial auth")
	}
	s.UpdateUsers(map[string]string{"alice": "new"})
	if _, err := c.assignIP("alice"); err == nil {
		t.Fatal("stale auth allocated address")
	}
	if len(s.byIP) != 0 {
		t.Fatal("stale auth indexed")
	}
}

func TestUnknownAuthenticationVersionNeverPublishes(t *testing.T) {
	s, peer, policy := concurrentServerFixture(t)
	control := newConcurrentControl(t, s, peer, policy, 41000, 10)
	startConcurrentCall(control, 1)
	if _, err := control.calls[1].assignIP("unknown"); err == nil {
		t.Fatal("version zero authenticated")
	}
}

func TestRemovedAccountCannotCommitOldCarrierCandidate(t *testing.T) {
	s, peer, policy := concurrentServerFixture(t)
	s.cfg.Users = map[string]string{"alice": "password"}
	control := newConcurrentControl(t, s, peer, policy, 41000, 10)
	startConcurrentCall(control, 1)
	c := control.calls[1]
	authenticateCarrierCall(t, c, "alice", "password")
	replacement := replacementFixture(t, s, peer, 3)
	pending := control.startCandidate(replacement, 3, policy, true)
	if pending == nil {
		t.Fatal("no candidate")
	}
	s.UpdateUsers(map[string]string{})
	pending.verified[c.id] = true
	control.commitCandidate(pending)
	if control.current.peer != peer || !c.draining {
		t.Fatal("removed account inherited carrier")
	}
}

func TestAsyncDeviceCompletionRejectedAfterAccountRemoval(t *testing.T) {
	s, peer, policy := concurrentServerFixture(t)
	s.UpdateUsers(map[string]string{"alice": "password"})
	control := newConcurrentControl(t, s, peer, policy, 41000, 10)
	startConcurrentCall(control, 1)
	c := control.calls[1]
	c.authenticate("alice")
	if _, err := c.assignIP("alice"); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	device := newConcurrentDevice()
	s.cfg.PacketDeviceFactory = func(string, net.IP, uint16) (io.ReadWriteCloser, error) {
		close(entered)
		<-release
		return device, nil
	}
	serverCallPPP{c}.NetworkUp(1400)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("factory not entered")
	}
	s.UpdateUsers(map[string]string{})
	close(release)
	// Check publication under lock; device.Close itself is asynchronous.
	c.mu.Lock()
	ready := c.ready
	draining := c.draining
	c.mu.Unlock()
	if ready || !draining {
		t.Fatal("removed account became ready")
	}
	c.beginDrain(errors.New("cleanup"))
}
