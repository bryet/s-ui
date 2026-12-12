//go:build linux && with_gvisor

package l2tp

import (
	"github.com/alireza0/s-ui/core/usersession"
	"net"
)

// Serialize administrative lifecycle operations, but never hold the read/state
// lock while closing stacks: routed callbacks may need it during shutdown.
func (i *Inbound) UpdateUsers(users []User) error {
	i.operations.Lock()
	defer i.operations.Unlock()
	i.mu.Lock()
	options := i.options
	options.Users = append([]User(nil), users...)
	if err := options.validate(); err != nil {
		i.mu.Unlock()
		return err
	}
	if i.closed {
		i.mu.Unlock()
		return net.ErrClosed
	}
	srv := i.server
	if len(users) == 0 {
		i.server = nil
	}
	i.options = options
	started := i.started
	i.mu.Unlock()
	if srv != nil {
		next := make(map[string]string, len(users))
		for _, u := range users {
			next[u.Name] = u.Password
		}
		srv.UpdateUsers(next)
		if len(users) == 0 {
			return srv.Close()
		}
	}
	if started && len(users) > 0 {
		i.mu.Lock()
		defer i.mu.Unlock()
		return i.startLocked()
	}
	return nil
}

var _ usersession.Closer = (*Inbound)(nil)
