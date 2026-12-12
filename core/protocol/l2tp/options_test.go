package l2tp

import "testing"

func TestOptionsAndResourceLimits(t *testing.T) {
	valid := Options{PublicIP: "192.0.2.1", PSK: "test", Users: []User{{"a", "b"}}}
	if err := valid.validate(); err != nil {
		t.Fatal(err)
	}
	if valid.Listen != "0.0.0.0" || valid.ListenPort != 500 || valid.Pool != "10.20.0.0/24" {
		t.Fatal("defaults changed")
	}
	for _, bad := range []Options{
		{PublicIP: "192.0.2.1", PSK: "test", ListenPort: 4500},
		{PublicIP: "192.0.2.1", PSK: "test", Listen: "::"},
		{PublicIP: "192.0.2.1", PSK: "test", Pool: "10.20.0.1/24"},
		{PublicIP: "192.0.2.1", PSK: "test", Users: []User{{"a", ""}}},
		{PublicIP: "192.0.2.1", PSK: "test", Limits: ResourceLimits{MemoryBytes: 1}},
	} {
		if bad.validate() == nil {
			t.Fatal("accepted invalid options")
		}
	}
}
func TestResourceBudgetBalanced(t *testing.T) {
	b := newResourceBudget(ResourceLimits{Sessions: 1, Connections: 2, ConnectionsPerUser: 1, MemoryBytes: 2 << 20})
	stack := b.reserve("a", true)
	if stack == nil {
		t.Fatal("stack refused")
	}
	if b.reserve("b", true) != nil {
		t.Fatal("stack cap bypassed")
	}
	a := b.reserve("a", false)
	if a == nil {
		t.Fatal("flow refused")
	}
	if b.reserve("a", false) != nil {
		t.Fatal("user cap bypassed")
	}
	bflow := b.reserve("b", false)
	if bflow == nil {
		t.Fatal("sibling refused")
	}
	a()
	a()
	bflow()
	stack()
	stack()
	if b.sessions != 0 || b.flows != 0 || b.memory != 0 || len(b.users) != 0 {
		t.Fatal("reservation leaked")
	}
}

func TestOptionsRejectUnsupportedProxyFields(t *testing.T) {
	var options Options
	for _, raw := range []string{`{"public_ip":"192.0.2.1","psk":"test","transport":{}}`, `{"public_ip":"192.0.2.1","psk":"test","tls":{}}`, `{"public_ip":"192.0.2.1","psk":"test","detour":"proxy"}`} {
		if options.UnmarshalJSON([]byte(raw)) == nil {
			t.Fatal("unsupported field accepted")
		}
	}
}
