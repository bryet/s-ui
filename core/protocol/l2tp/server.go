package l2tp

import (
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"

	"github.com/alireza0/s-ui/core/protocol/l2tp/dataplane"
	engine "github.com/alireza0/s-ui/core/protocol/l2tp/internal/l2tp"
	"github.com/alireza0/s-ui/core/protocol/l2tp/internal/vlog"
)

type PacketDevice = io.ReadWriteCloser
type PacketDeviceFactory func(string, net.IP, uint16) (PacketDevice, error)

type ServerConfig struct {
	ListenIP, PublicIP, PSK, Pool string
	Port                          int
	Users                         map[string]string
	DNS                           []net.IP
	Logger                        *slog.Logger
	PacketDeviceFactory           PacketDeviceFactory
}

type Server struct{ eng *engine.Server }

// The panel server always owns per-call memory devices. No host TUN, routes,
// NAT, subprocess, or independent client registry is available here.
func NewServer(cfg ServerConfig) (*Server, error) {
	if cfg.PSK == "" || len(cfg.Users) == 0 || cfg.PacketDeviceFactory == nil {
		return nil, fmt.Errorf("l2tp: PSK, users and session device factory are required")
	}
	if cfg.Port < 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("l2tp: invalid IKE port")
	}
	options := Options{Listen: cfg.ListenIP, ListenPort: uint16(cfg.Port), PublicIP: cfg.PublicIP, PSK: cfg.PSK, Pool: cfg.Pool}
	for name, password := range cfg.Users {
		options.Users = append(options.Users, User{Name: name, Password: password})
	}
	if err := options.Validate(); err != nil {
		return nil, err
	}
	cfg.ListenIP, cfg.PublicIP, cfg.Port, cfg.Pool = options.Listen, options.PublicIP, int(options.ListenPort), options.Pool
	cfg.Users = maps.Clone(cfg.Users)
	pool, gateway, err := dataplane.NewAddrPool(cfg.Pool)
	if err != nil {
		return nil, err
	}
	ike, err := listenServerUDP(net.ParseIP(cfg.ListenIP), cfg.Port)
	if err != nil {
		return nil, fmt.Errorf("l2tp: bind IKE: %w", err)
	}
	natt, err := listenServerUDP(net.ParseIP(cfg.ListenIP), 4500)
	if err != nil {
		_ = ike.Close()
		return nil, fmt.Errorf("l2tp: bind NAT-T: %w", err)
	}
	return &Server{eng: engine.NewServer(ike, natt, nil, engine.ServerConfig{
		PSK: []byte(cfg.PSK), Users: cfg.Users, PublicIP: net.ParseIP(cfg.PublicIP), Pool: pool,
		Gateway: gateway, DNS: cfg.DNS, Logger: vlog.From(cfg.Logger), PacketDeviceFactory: cfg.PacketDeviceFactory,
	})}, nil
}

func listenServerUDP(ip net.IP, port int) (*net.UDPConn, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: port})
	if err != nil {
		return nil, err
	}
	if err := conn.SetReadBuffer(4 << 20); err != nil {
		slog.Warn("l2tp: read buffer tuning", "error", err)
	}
	if err := conn.SetWriteBuffer(4 << 20); err != nil {
		slog.Warn("l2tp: write buffer tuning", "error", err)
	}
	return conn, nil
}
func (s *Server) ListenAndServe() error               { return s.eng.Serve() }
func (s *Server) Close() error                        { return s.eng.Close() }
func (s *Server) UpdateUsers(users map[string]string) { s.eng.UpdateUsers(users) }
func (s *Server) KickUserSessions(user string) int    { return s.eng.KickUserSessions(user) }
func (s *Server) CloseUserSessions(keep map[string]struct{}) int {
	return s.eng.CloseUserSessions(keep)
}
