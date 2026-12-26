package lan

import (
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

func ips(list ...string) (out []netip.Addr) {
	for _, s := range list {
		out = append(out, netip.MustParseAddr(s))
	}
	return out
}

func TestChoixDesAdresses(t *testing.T) {
	const wifi = net.FlagUp | net.FlagBroadcast | net.FlagMulticast
	loop := card{"lo", net.FlagUp | net.FlagLoopback, ips("127.0.0.1", "::1")}
	box := card{"Wi-Fi", wifi, ips("fe80::1", "2001:db8::20", "192.168.1.20")}
	cable := card{"Ethernet 2", wifi, ips("10.0.0.5")}
	for name, k := range map[string]struct {
		cards []card
		out   string
		want  []netip.Addr
	}{
		"une seule carte":                      {[]card{loop, box}, "192.168.1.20", ips("192.168.1.20")},
		"celle de la box passe devant":         {[]card{cable, box}, "192.168.1.20", ips("192.168.1.20", "10.0.0.5")},
		"machines virtuelles écartées":         {[]card{{"docker0", wifi, ips("172.17.0.1")}, {"VirtualBox Host-Only Network", wifi, ips("192.168.56.1")}, {"vEthernet (WSL)", wifi, ips("172.28.0.1")}, {"bridge100", wifi, ips("192.168.64.1")}, box}, "192.168.1.20", ips("192.168.1.20")},
		"commutateur virtuel relié à la box":   {[]card{{"vEthernet (Externe)", wifi, ips("192.168.1.21")}}, "192.168.1.21", ips("192.168.1.21")},
		"VPN actif : l'adresse de la box":      {[]card{{"utun4", net.FlagUp | net.FlagPointToPoint, ips("10.8.0.2")}, {"ProtonVPN", net.FlagUp, ips("10.2.0.2")}, box}, "10.8.0.2", ips("192.168.1.20")},
		"carte débranchée":                     {[]card{{"Wi-Fi", net.FlagBroadcast, ips("192.168.1.20")}}, "192.168.1.20", nil},
		"adresse publique ou sans box (169.…)": {[]card{{"eth0", wifi, ips("203.0.113.7", "169.254.3.4")}}, "203.0.113.7", nil},
		"aucun réseau":                         {[]card{loop}, "", nil},
	} {
		out, _ := netip.ParseAddr(k.out)
		if got := choose(k.cards, out); !slices.Equal(got, k.want) {
			t.Errorf("%s : %v, attendu %v", name, got, k.want)
		}
	}
}

func TestSeulLeReseauLocalEstAdmis(t *testing.T) {
	for ip, want := range map[string]bool{
		"192.168.1.30": true, "10.1.2.3": true, "172.20.10.2": true, "127.0.0.1": true, "169.254.1.1": true,
		"8.8.8.8": false, "172.32.0.1": false, "192.169.1.1": false, "100.64.0.1": false, "2001:db8::1": false,
	} {
		if got := near(&net.TCPAddr{IP: net.ParseIP(ip), Port: 4000}); got != want {
			t.Errorf("%s : %v, attendu %v", ip, got, want)
		}
	}
}

// visitor simule un appareil qui se connecte depuis une adresse choisie.
type visitor struct {
	net.Conn
	from   net.Addr
	closed *bool
}

func (v visitor) RemoteAddr() net.Addr { return v.from }
func (v visitor) Close() error         { *v.closed = true; return nil }

type queue struct {
	net.Listener
	waiting []net.Conn
}

func (q *queue) Accept() (net.Conn, error) {
	if len(q.waiting) == 0 {
		return nil, io.EOF
	}
	c := q.waiting[0]
	q.waiting = q.waiting[1:]
	return c, nil
}

func TestConnexionDepuisInternet(t *testing.T) {
	var outside, inside bool
	l := private{&queue{waiting: []net.Conn{
		visitor{from: &net.TCPAddr{IP: net.IPv4(203, 0, 113, 9)}, closed: &outside},
		visitor{from: &net.TCPAddr{IP: net.IPv4(192, 168, 1, 30)}, closed: &inside},
	}}}
	c, err := l.Accept()
	if err != nil || !strings.HasPrefix(c.RemoteAddr().String(), "192.168.1.30") {
		t.Fatalf("connexion reçue : %v, %v", c, err)
	}
	if !outside || inside {
		t.Errorf("coupée : Internet %v, réseau local %v", outside, inside)
	}
	if _, err := l.Accept(); err != io.EOF {
		t.Errorf("l'arrêt de l'écoute doit être transmis : %v", err)
	}
}

func TestEcoute(t *testing.T) {
	l, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(c, "bonjour")
			_ = c.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).AddrPort().Port()
	for _, ip := range append(ips("127.0.0.1"), Addresses()...) {
		c, err := net.DialTimeout("tcp4", netip.AddrPortFrom(ip, port).String(), 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if raw, _ := io.ReadAll(c); string(raw) != "bonjour" {
			t.Errorf("%v : %q", ip, raw)
		}
		_ = c.Close()
	}
	t.Logf("adresses de cette machine : %v", Addresses())
	if out := outgoing(); out.IsPrivate() && len(Addresses()) == 0 {
		t.Errorf("aucune adresse proposée, alors que cette machine utilise %v", out)
	}
}
