package l2tp

import (
	"github.com/alireza0/s-ui/core/protocol/l2tp/internal/mschap"
	"testing"
)

func TestUserUpdateRevokesChangedAccountOnly(t *testing.T) {
	s, p, policy := concurrentServerFixture(t)
	s.cfg.Users = map[string]string{"a": "one", "b": "two"}
	c := newConcurrentControl(t, s, p, policy, 1701, 9)
	startConcurrentCall(c, 1)
	startConcurrentCall(c, 2)
	serverCallPPP{c.calls[1]}.Authenticated("a", "one", [mschap.NTResponseLen]byte{})
	serverCallPPP{c.calls[2]}.Authenticated("b", "two", [mschap.NTResponseLen]byte{})
	s.UpdateUsers(map[string]string{"a": "changed", "b": "two"})
	if !c.calls[1].draining || c.calls[2].draining {
		t.Fatal("wrong account revoked")
	}
	if got, ok := s.auth("a"); !ok || got != "changed" {
		t.Fatal("new auth map not published")
	}
}
func TestOldAuthCallbackCannotPublishAfterPasswordUpdate(t *testing.T) {
	s, p, policy := concurrentServerFixture(t)
	s.cfg.Users = map[string]string{"a": "old"}
	c := newConcurrentControl(t, s, p, policy, 1701, 9)
	startConcurrentCall(c, 1)
	s.UpdateUsers(map[string]string{"a": "new"})
	serverCallPPP{c.calls[1]}.Authenticated("a", "old", [mschap.NTResponseLen]byte{})
	if !c.calls[1].draining || c.calls[1].username != "" {
		t.Fatal("old callback resurrected access")
	}
}

func TestNewCallInvalidatesPendingAccountProof(t *testing.T) {
	s, p, policy := concurrentServerFixture(t)
	c := newConcurrentControl(t, s, p, policy, 1701, 9)
	c.pendingCarrier = &carrierTransition{}
	startConcurrentCall(c, 1)
	if c.pendingCarrier != nil {
		t.Fatal("old proof snapshot survived new call")
	}
}

func TestNewCallDoesNotInheritNoncurrentCarrier(t *testing.T) {
	s, p, policy := concurrentServerFixture(t)
	c := newConcurrentControl(t, s, p, policy, 1701, 9)
	other := carrierKey{p, 22}
	c.provedPeers = map[carrierKey]bool{other: true}
	c.carriers[other] = true
	startConcurrentCall(c, 1)
	if c.carriers[other] || c.provedPeers[other] {
		t.Fatal("new account set inherited inactive carrier")
	}
}
