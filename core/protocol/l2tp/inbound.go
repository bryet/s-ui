//go:build linux && with_gvisor

package l2tp

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/log"
	tun "github.com/sagernet/sing-tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type Inbound struct {
	inbound.Adapter
	ctx         context.Context
	router      adapter.Router
	logger      log.ContextLogger
	options     Options
	budget      *resourceBudget
	mu          sync.Mutex
	lifecycleMu sync.Mutex
	started     bool
	server      *Server
	closed      bool
	serveErr    error
}

func newInbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options Options) (adapter.Inbound, error) {
	return &Inbound{Adapter: inbound.NewAdapter(Type, tag), ctx: ctx, router: router, logger: logger, options: options, budget: newResourceBudget(options.Limits)}, nil
}

func (i *Inbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		i.mu.Lock()
		i.ctx = scope.Context()
		i.mu.Unlock()
		scope.Add(i.Close)
	}
	if stage != adapter.StartStatePostStart {
		return nil
	}
	i.lifecycleMu.Lock()
	defer i.lifecycleMu.Unlock()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return net.ErrClosed
	}
	i.started = true
	i.mu.Unlock()
	return i.startServer()
}

// lifecycleMu serializes bind/update/close, but mu is never held across device
// factories or server shutdown. Empty users keeps a healthy dormant object.
func (i *Inbound) startServer() error {
	i.mu.Lock()
	if i.closed || !i.started || i.server != nil || len(i.options.Users) == 0 {
		i.mu.Unlock()
		return nil
	}
	options, ctx := i.options, i.ctx
	i.mu.Unlock()
	pool := netip.MustParsePrefix(options.Pool)
	gateway := pool.Addr().Next()
	users := make(map[string]string, len(options.Users))
	for _, u := range options.Users {
		users[u.Name] = u.Password
	}
	srv, err := NewServer(ServerConfig{
		ListenIP: options.Listen, PublicIP: options.PublicIP, Port: int(options.ListenPort), PSK: options.PSK, Users: users, Pool: options.Pool,
		Logger: slog.New(protocolLogHandler{logger: i.logger}), DNS: []net.IP{gateway.AsSlice()},
		PacketDeviceFactory: func(user string, address net.IP, mtu uint16) (PacketDevice, error) {
			return newSessionDevice(ctx, i, user, netip.MustParseAddr(address.String()), netip.PrefixFrom(gateway, pool.Bits()), mtu)
		},
	})
	if err != nil {
		i.mu.Lock()
		i.serveErr = err
		i.mu.Unlock()
		return err
	}
	i.mu.Lock()
	i.server = srv
	i.serveErr = nil
	i.mu.Unlock()
	go i.serve(srv)
	i.logger.Info("L2TP/IPsec listening on ", options.Listen, ":", options.ListenPort, " and UDP/4500")
	return nil
}

func (i *Inbound) Close() error {
	i.lifecycleMu.Lock()
	defer i.lifecycleMu.Unlock()
	i.mu.Lock()
	i.closed = true
	srv := i.server
	i.server = nil
	i.mu.Unlock()
	if srv != nil {
		srv.UpdateUsers(nil)
		return srv.Close()
	}
	return nil
}

func (i *Inbound) serve(srv *Server) {
	err := srv.ListenAndServe()
	i.mu.Lock()
	failed := !i.closed && i.server == srv
	if failed {
		if err == nil {
			err = fmt.Errorf("l2tp: listener exited unexpectedly")
		}
		i.serveErr = err
	}
	i.mu.Unlock()
	if failed {
		i.logger.Error("L2TP listener stopped: ", err)
		_ = srv.Close()
	}
}

// One handler and stack per authenticated PPP session prevents address reuse
// from inheriting a previous user's connections or routing identity.
type sessionHandler struct {
	inbound   *Inbound
	user      string
	address   netip.Addr
	ctx       context.Context
	flowMu    sync.Mutex
	flows     map[*flowLease]struct{}
	udpFlows  uint32
	closed    bool
	icmpMu    sync.Mutex
	icmpPorts map[tun.Port]*sessionICMPPort
}

func (h *sessionHandler) metadata(network string, source, destination M.Socksaddr) adapter.InboundContext {
	return adapter.InboundContext{Inbound: h.inbound.Tag(), InboundType: Type, User: h.user, Network: network, Source: source, Destination: destination}
}

func (h *sessionHandler) JudgeFlow(network uint8, source, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	if source.Addr() != h.address {
		return tun.FlowVerdict{Action: tun.ActionDrop}
	}
	// Always enter Route*ConnectionEx with the authenticated User attached.
	// A packet-level bypass would skip the panel's tracking and quota hooks.
	if network == 6 || network == 17 {
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}
	if network == 1 {
		return h.judgeICMP(source, destination, firstPacket)
	}
	return tun.FlowVerdict{Action: tun.ActionReject}
}

func (h *sessionHandler) NewConnectionEx(ctx context.Context, conn net.Conn, source, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	lease, err := h.reserveFlow(false, conn.Close, onClose)
	if err != nil {
		_ = conn.Close()
		if onClose != nil {
			onClose(err)
		}
		return
	}
	h.inbound.router.RouteConnectionEx(log.ContextWithNewID(ctx), &budgetConn{Conn: conn, lease: lease}, h.metadata(N.NetworkTCP, source, destination), lease.close)
}

func (h *sessionHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	lease, err := h.reserveFlow(true, conn.Close, onClose)
	if err != nil {
		_ = conn.Close()
		if onClose != nil {
			onClose(err)
		}
		return
	}
	h.inbound.router.RoutePacketConnectionEx(log.ContextWithNewID(ctx), &budgetPacketConn{PacketConn: conn, lease: lease}, h.metadata(N.NetworkUDP, source, destination), lease.close)
}

func (h *sessionHandler) NewDNSPacket(payload []byte, source, destination M.Socksaddr, writer N.PacketWriter) {
	if h.ctx == nil || h.ctx.Err() != nil {
		return
	}
	h.inbound.router.HijackDNSPacket(log.ContextWithNewID(h.ctx), payload, writer, h.metadata(N.NetworkUDP, source, destination))
}

func newSessionDevice(ctx context.Context, i *Inbound, user string, address netip.Addr, gateway netip.Prefix, mtu uint16) (*packetDevice, error) {
	return buildSessionDevice(ctx, i, user, address, gateway, mtu, tun.NewStack)
}

func buildSessionDevice(ctx context.Context, i *Inbound, user string, address netip.Addr, gateway netip.Prefix, mtu uint16, factory func(string, tun.StackOptions) (tun.Stack, error)) (*packetDevice, error) {
	release := i.resourceBudget().reserve(user, true)
	if release == nil {
		return nil, fmt.Errorf("l2tp: session resource limit exceeded")
	}
	d := newPacketDevice(ctx, mtu)
	d.release = release
	h := &sessionHandler{inbound: i, user: user, address: address, ctx: d.ctx}
	d.handler = h
	stack, err := factory("gvisor", tun.StackOptions{
		Context: d.ctx, Tun: d, TunOptions: tun.Options{MTU: uint32(mtu), Inet4Address: []netip.Prefix{gateway}},
		UDPTimeout: 5 * time.Minute, ICMPTimeout: time.Second,
		UDPNATMax: i.resourceBudget().limits.UDPNATPerSession,
		Handler:   h, Logger: i.logger,
	})
	if err != nil {
		d.Close()
		return nil, err
	}
	d.stack = stack
	if err = stack.Start(); err != nil {
		d.Close()
		return nil, fmt.Errorf("l2tp: start userspace stack: %w", err)
	}
	return d, nil
}

// HealthError lets the panel distinguish a live process from a dead listener.
func (i *Inbound) HealthError() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.serveErr
}
