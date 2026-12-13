package l2tp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/log"
)

const Type = "l2tp"

type User struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

type Options struct {
	Listen     string         `json:"listen,omitempty"`
	ListenPort uint16         `json:"listen_port,omitempty"`
	PublicIP   string         `json:"public_ip"`
	PSK        string         `json:"psk"`
	Pool       string         `json:"pool,omitempty"`
	Users      []User         `json:"users,omitempty"`
	Limits     ResourceLimits `json:"limits,omitempty"`
}

// Reject generic proxy/TLS fields even when configuration bypasses the panel.
func (o *Options) UnmarshalJSON(data []byte) error {
	type plain Options
	var decoded plain
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*o = Options(decoded)
	return nil
}

func (o *Options) validate() error {
	if o.Listen == "" {
		o.Listen = "0.0.0.0"
	}
	if a, err := netip.ParseAddr(o.Listen); err != nil || !a.Is4() {
		return fmt.Errorf("l2tp: listen must be an IPv4 address")
	}
	if a, err := netip.ParseAddr(o.PublicIP); err != nil || !a.Is4() || a.IsUnspecified() || a.IsMulticast() {
		return fmt.Errorf("l2tp: public_ip must be a concrete IPv4 address")
	}
	if o.ListenPort == 0 {
		o.ListenPort = 500
	}
	if o.ListenPort == 4500 {
		return fmt.Errorf("l2tp: IKE port conflicts with NAT-T port 4500")
	}
	if o.PSK == "" {
		return fmt.Errorf("l2tp: PSK is required")
	}
	if o.Pool == "" {
		o.Pool = "10.20.0.0/24"
	}
	p, err := netip.ParsePrefix(o.Pool)
	if err != nil || !p.Addr().Is4() || p.Bits() < 16 || p.Bits() > 29 || p != p.Masked() || !p.Addr().IsPrivate() {
		return fmt.Errorf("l2tp: pool must be a canonical private IPv4 /16 through /29 subnet")
	}
	// Empty users is a dormant panel inbound, not a failed configuration.
	if err := ValidateUsers(o.Users); err != nil {
		return err
	}
	if err := o.Limits.validate(); err != nil {
		return err
	}
	return nil
}

func (o *Options) Validate() error { return o.validate() }

func ValidateUsers(users []User) error {
	seen := make(map[string]bool, len(users))
	for _, u := range users {
		if u.Name == "" || u.Password == "" || seen[u.Name] {
			return fmt.Errorf("l2tp: empty or duplicate user credentials")
		}
		seen[u.Name] = true
	}
	return nil
}

func RegisterInbound(registry *inbound.Registry) {
	inbound.Register[Options](registry, Type, func(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options Options) (adapter.Inbound, error) {
		if err := options.validate(); err != nil {
			return nil, err
		}
		return newInbound(ctx, router, logger, tag, options)
	})
}
