package l2tp

import "errors"

// UpdateUsers publishes credentials before cutting affected sessions. Callback
// publication is serialized by s.mu, so an old CHAP result cannot resurrect one.
func (s *Server) UpdateUsers(users map[string]string) {
	next := make(map[string]string, len(users))
	for user, password := range users {
		next[user] = password
	}
	s.mu.Lock()
	s.cfg.Users = next
	var stale []*serverCall
	for _, c := range s.byIP {
		c.mu.Lock()
		password, ok := next[c.username]
		if c.username != "" && (!ok || password != c.password) {
			c.ready = false
			stale = append(stale, c)
		}
		c.mu.Unlock()
	}
	// Any pending proof contains a credential snapshot. Rebuild it on next use.
	for _, t := range s.byTunnel {
		t.mu.Lock()
		t.pendingCarrier = nil
		keep := t.provedPeers[t.current]
		t.provedPeers = make(map[carrierKey]bool)
		if keep {
			t.provedPeers[t.current] = true
		}
		// Only the selected carrier continues; other SA proofs cannot authorize
		// a new account set. Original owner remains valid for its fresh PPP auth.
		for key := range t.carriers {
			if key != t.current {
				delete(t.carriers, key)
			}
		}
		t.mu.Unlock()
	}
	s.mu.Unlock()
	for _, c := range stale {
		c.beginDrain(errors.New("l2tp: user removed or credentials changed"))
	}
}
