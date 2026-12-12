package l2tp

import (
	"fmt"
	"io"
	"log/slog"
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
	PacketDeviceFactory           PacketDeviceFactory
	Logger                        *slog.Logger
}
type Server struct{ eng *engine.Server }

func NewServer(cfg ServerConfig) (*Server, error) {
	if cfg.PacketDeviceFactory == nil {
		return nil, fmt.Errorf("l2tp: userspace packet device is required")
	}
	opts := Options{Listen: cfg.ListenIP, PublicIP: cfg.PublicIP, PSK: cfg.PSK, Pool: cfg.Pool}
	if cfg.Port < 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("l2tp: invalid IKE port")
	}
	opts.ListenPort = uint16(cfg.Port)
	for u, p := range cfg.Users {
		opts.Users = append(opts.Users, User{u, p})
	}
	if err := opts.validate(); err != nil {
		return nil, err
	}
	pool, gateway, err := dataplane.NewAddrPool(opts.Pool)
	if err != nil {
		return nil, err
	}
	ike, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(opts.Listen), Port: int(opts.ListenPort)})
	if err != nil {
		return nil, fmt.Errorf("l2tp: bind IKE: %w", err)
	}
	natt, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(opts.Listen), Port: 4500})
	if err != nil {
		ike.Close()
		return nil, fmt.Errorf("l2tp: bind NAT-T: %w", err)
	}
	eng := engine.NewServer(ike, natt, nil, engine.ServerConfig{PSK: []byte(opts.PSK), Users: cfg.Users,
		PublicIP: net.ParseIP(opts.PublicIP), Pool: pool, Gateway: gateway, DNS: cfg.DNS,
		PacketDeviceFactory: cfg.PacketDeviceFactory, Logger: vlog.From(cfg.Logger)})
	return &Server{eng: eng}, nil
}
func (s *Server) ListenAndServe() error               { return s.eng.Serve() }
func (s *Server) Close() error                        { return s.eng.Close() }
func (s *Server) KickUserSessions(user string) int    { return s.eng.KickUserSessions(user) }
func (s *Server) UpdateUsers(users map[string]string) { s.eng.UpdateUsers(users) }
