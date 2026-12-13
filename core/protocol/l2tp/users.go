//go:build linux && with_gvisor

package l2tp

import "net"

func (i *Inbound) UpdateUsers(users []User) error {
	if err := ValidateUsers(users); err != nil {
		return err
	}
	copyUsers := append([]User(nil), users...)
	i.lifecycleMu.Lock()
	defer i.lifecycleMu.Unlock()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return net.ErrClosed
	}
	i.options.Users = copyUsers
	srv := i.server
	if len(users) == 0 {
		i.server = nil
		i.serveErr = nil
	}
	i.mu.Unlock()
	if srv != nil {
		if len(users) == 0 {
			srv.UpdateUsers(nil)
			return srv.Close()
		}
		table := make(map[string]string, len(users))
		for _, u := range users {
			table[u.Name] = u.Password
		}
		srv.UpdateUsers(table)
		return nil
	}
	return i.startServer()
}
func (i *Inbound) KickUserSessions(user string) int {
	i.mu.Lock()
	srv := i.server
	i.mu.Unlock()
	if srv == nil {
		return 0
	}
	return srv.KickUserSessions(user)
}
func (i *Inbound) CloseUserSessions(keep map[string]struct{}) int {
	i.mu.Lock()
	srv := i.server
	i.mu.Unlock()
	if srv == nil {
		return 0
	}
	return srv.CloseUserSessions(keep)
}
