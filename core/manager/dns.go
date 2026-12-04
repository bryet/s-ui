package manager

import (
	"context"
	"os"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

var _ adapter.DNSTransportManager = (*DNSTransportManager)(nil)

type DNSTransportManager struct {
	registry         adapter.DNSTransportRegistry
	outbound         adapter.OutboundManager
	defaultTag       string
	scopes           componentScopes
	access           sync.RWMutex
	transports       []adapter.DNSTransport
	transportByTag   map[string]adapter.DNSTransport
	defaultTransport adapter.DNSTransport
	fakeIPTransport  adapter.FakeIPTransport
}

func NewDNSTransportManager(logger log.ContextLogger, registry adapter.DNSTransportRegistry, outbound adapter.OutboundManager, defaultTag string) *DNSTransportManager {
	return &DNSTransportManager{
		registry:       registry,
		scopes:         newComponentScopes(logger),
		outbound:       outbound,
		defaultTag:     defaultTag,
		transportByTag: make(map[string]adapter.DNSTransport),
	}
}

// Prepare binds constructor cleanup before a later server or outbound can fail.
func (m *DNSTransportManager) Prepare(scope *adapter.Scope) {
	m.scopes.bind(scope)
}

// Initialize resolves the default before DNS/routing rules are validated.
func (m *DNSTransportManager) Initialize(fallback func() (adapter.DNSTransport, error)) error {
	m.access.Lock()
	defer m.access.Unlock()
	if m.defaultTag != "" && m.defaultTransport == nil {
		return E.New("default DNS server not found: ", m.defaultTag)
	}
	if m.defaultTransport == nil {
		transport, err := fallback()
		if err != nil {
			return E.Cause(err, "default DNS server fallback")
		}
		m.transports = append(m.transports, transport)
		m.transportByTag[transport.Tag()] = transport
		m.defaultTransport = transport
		if err := m.scopes.prepare("dns/"+transport.Type()+"["+transport.Tag()+"]", transport); err != nil {
			return err
		}
	}
	_, err := m.sortTransports(m.transports)
	return err
}

func (m *DNSTransportManager) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	m.scopes.attach(stage, scope)
	m.access.RLock()
	transports := append([]adapter.DNSTransport(nil), m.transports...)
	m.access.RUnlock()
	if stage == adapter.StartStateStart {
		return m.startTransports(transports)
	}
	for _, transport := range transports {
		if err := m.scopes.start("dns/"+transport.Type()+"["+transport.Tag()+"]", transport, stage); err != nil {
			return err
		}
	}
	return nil
}

func (m *DNSTransportManager) startTransports(transports []adapter.DNSTransport) error {
	sorted, err := m.sortTransports(transports)
	if err != nil {
		return err
	}
	for _, transport := range sorted {
		if err := m.scopes.start("dns/"+transport.Type()+"["+transport.Tag()+"]", transport, adapter.StartStateStart); err != nil {
			return err
		}
	}
	return nil
}

func (m *DNSTransportManager) sortTransports(transports []adapter.DNSTransport) ([]adapter.DNSTransport, error) {
	sortedTransports := make([]adapter.DNSTransport, 0, len(transports))
	sorted := make(map[string]bool)
	for {
		canContinue := false
	sortOne:
		for _, transportToSort := range transports {
			transportTag := transportToSort.Tag()
			if sorted[transportTag] {
				continue
			}
			dependencies := transportToSort.Dependencies()
			for _, dependency := range dependencies {
				if !sorted[dependency] {
					continue sortOne
				}
			}
			sorted[transportTag] = true
			canContinue = true
			sortedTransports = append(sortedTransports, transportToSort)
		}
		if len(sorted) == len(transports) {
			break
		}
		if canContinue {
			continue
		}
		currentTransport := common.Find(transports, func(it adapter.DNSTransport) bool {
			return !sorted[it.Tag()]
		})
		var lintTransport func(oTree []string, oCurrent adapter.DNSTransport) error
		lintTransport = func(oTree []string, oCurrent adapter.DNSTransport) error {
			problemTransportTag := common.Find(oCurrent.Dependencies(), func(it string) bool {
				return !sorted[it]
			})
			if common.Contains(oTree, problemTransportTag) {
				return E.New("circular server dependency: ", strings.Join(oTree, " -> "), " -> ", problemTransportTag)
			}
			problemTransport := m.transportByTag[problemTransportTag]
			if problemTransport == nil {
				return E.New("dependency[", problemTransportTag, "] not found for server[", oCurrent.Tag(), "]")
			}
			return lintTransport(append(oTree, problemTransportTag), problemTransport)
		}
		return nil, lintTransport([]string{currentTransport.Tag()}, currentTransport)
	}
	return sortedTransports, nil
}

func (m *DNSTransportManager) Transports() []adapter.DNSTransport {
	m.access.RLock()
	defer m.access.RUnlock()
	return m.transports
}

func (m *DNSTransportManager) Transport(tag string) (adapter.DNSTransport, bool) {
	m.access.RLock()
	outbound, found := m.transportByTag[tag]
	m.access.RUnlock()
	return outbound, found
}

func (m *DNSTransportManager) Default() adapter.DNSTransport {
	m.access.RLock()
	defer m.access.RUnlock()
	return m.defaultTransport
}

func (m *DNSTransportManager) FakeIP() adapter.FakeIPTransport {
	m.access.RLock()
	defer m.access.RUnlock()
	return m.fakeIPTransport
}

func (m *DNSTransportManager) Create(ctx context.Context, logger log.ContextLogger, tag string, transportType string, options any) error {
	if tag == "" {
		return os.ErrInvalid
	}
	m.access.RLock()
	_, loaded := m.transportByTag[tag]
	m.access.RUnlock()
	if loaded {
		return E.New("duplicate DNS server tag: ", tag)
	}
	transport, err := m.registry.CreateDNSTransport(ctx, logger, tag, transportType, options)
	if err != nil {
		return err
	}
	name := "dns/" + transport.Type() + "[" + tag + "]"
	if err = m.scopes.prepare(name, transport); err != nil {
		return err
	}
	m.access.Lock()
	defer m.access.Unlock()
	if _, loaded = m.transportByTag[tag]; loaded {
		return E.Errors(E.New("duplicate DNS server tag: ", tag), m.scopes.close(transport))
	}
	// Keep rejected transports owned so candidate failure releases them too.
	m.transports = append(m.transports, transport)
	m.transportByTag[tag] = transport
	if tag == m.defaultTag || (m.defaultTag == "" && m.defaultTransport == nil) {
		if transport.Type() == C.DNSTypeFakeIP {
			return E.New("default server cannot be fakeip")
		}
		m.defaultTransport = transport
	}
	if transport.Type() == C.DNSTypeFakeIP {
		if m.fakeIPTransport != nil {
			return E.New("multiple fakeip server are not supported")
		}
		m.fakeIPTransport = transport.(adapter.FakeIPTransport)
	}
	return nil
}
