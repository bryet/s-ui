package l2tp

import (
	"errors"
	"maps"
)

type accountSnapshot struct {
	password string
	version  uint64
}

// Lock order is usersMu -> Server.mu -> control.mu -> call.mu. Auth/AssignIP
// may run under PPP's own mutex; no path holding usersMu calls back into PPP,
// constructs a device, or closes one.
func (s *Server) UpdateUsers(users map[string]string) {
	copyUsers := maps.Clone(users)
	s.usersMu.Lock()
	s.ensureUsersLocked()
	changed := make(map[string]bool)
	next := make(map[string]accountSnapshot, len(copyUsers))
	for user, password := range copyUsers {
		old, ok := s.accounts[user]
		if ok && old.password == password {
			next[user] = old
		} else {
			s.userVersion++
			next[user] = accountSnapshot{password, s.userVersion}
			changed[user] = true
		}
	}
	for user := range s.accounts {
		if _, ok := next[user]; !ok {
			changed[user] = true
		}
	}
	s.accounts = next
	var cleanup []func()
	for _, c := range s.snapshotCalls() {
		c.control.mu.Lock()
		c.mu.Lock()
		if changed[c.username] {
			// Mark unavailable before releasing the account publication lock.
			if finish := c.prepareDrainLocked(errors.New("l2tp: account changed or removed")); finish != nil {
				call := c
				cleanup = append(cleanup, func() {
					finish()
					call.control.tunnel.CloseCall(call.id, errors.New("l2tp: account changed or removed"))
				})
			}
			for _, proof := range c.control.provedPeers {
				delete(proof, c)
			}
		}
		c.mu.Unlock()
		if len(changed) > 0 {
			c.control.pendingCarrier = nil
			c.control.authRevision++
			clear(c.control.authorizedPeers)
		}
		c.control.mu.Unlock()
	}
	s.usersMu.Unlock()
	for _, finish := range cleanup {
		finish()
	}
}

func (s *Server) ensureUsersLocked() {
	if s.accounts != nil {
		return
	}
	s.accounts = make(map[string]accountSnapshot, len(s.cfg.Users))
	for user, password := range s.cfg.Users {
		s.userVersion++
		s.accounts[user] = accountSnapshot{password, s.userVersion}
	}
}

// Caller holds usersMu.
func (s *Server) currentAccount(user string, version uint64) bool {
	account, ok := s.accounts[user]
	return ok && version != 0 && account.version == version
}
func (s *Server) account(user string) (accountSnapshot, bool) {
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	s.ensureUsersLocked()
	account, ok := s.accounts[user]
	return account, ok
}
func (s *Server) snapshotCalls() []*serverCall {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var calls []*serverCall
	for _, t := range s.byTunnel {
		t.mu.Lock()
		for _, c := range t.calls {
			calls = append(calls, c)
		}
		t.mu.Unlock()
	}
	return calls
}
func (s *Server) CloseUserSessions(keep map[string]struct{}) int {
	n := 0
	for _, c := range s.snapshotCalls() {
		c.mu.Lock()
		user, closed := c.username, c.closed || c.draining
		c.mu.Unlock()
		if _, ok := keep[user]; user != "" && !closed && !ok {
			c.beginDrain(errors.New("l2tp: account disabled"))
			n++
		}
	}
	return n
}
func (c *serverCall) authenticate(user string) (string, bool) {
	s := c.control.srv
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	s.ensureUsersLocked()
	account, ok := s.accounts[user]
	c.mu.Lock()
	c.authVersion, c.authUser = account.version, user
	c.mu.Unlock()
	return account.password, ok
}

// Caller holds usersMu and call.mu.
func (c *serverCall) accountValidLocked() bool {
	return c.authUser == c.username && c.control.srv.currentAccount(c.username, c.authVersion)
}
