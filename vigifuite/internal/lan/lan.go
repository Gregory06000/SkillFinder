// Package lan ouvre l'application aux appareils du réseau local, et à eux seuls.
package lan

import (
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
)

// Listen écoute un port sur toutes les adresses de cet appareil. Seules les
// connexions du réseau local aboutissent, même si la box redirige ce port. L'IPv6
// est exclu, car une adresse IPv6 est souvent joignable depuis Internet.
func Listen(port int) (net.Listener, error) {
	l, err := net.Listen("tcp4", ":"+strconv.Itoa(port))
	if err != nil {
		return nil, err
	}
	return private{l}, nil
}

type private struct{ net.Listener }

func (l private) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil || near(c.RemoteAddr()) {
			return c, err
		}
		_ = c.Close()
	}
}

// near indique si une adresse appartient à cet appareil ou à un réseau local.
func near(a net.Addr) bool {
	tcp, ok := a.(*net.TCPAddr)
	if !ok {
		return false
	}
	ip := tcp.AddrPort().Addr().Unmap()
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

// Addresses renvoie les adresses de cet appareil sur le réseau local, la plus
// probable en premier.
func Addresses() []netip.Addr {
	out := outgoing()
	list, err := net.Interfaces()
	if err != nil && out.IsPrivate() {
		return []netip.Addr{out} // certains systèmes interdisent de lire la liste
	}
	var cards []card
	for _, i := range list {
		c := card{name: i.Name, flags: i.Flags}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				c.ips = append(c.ips, p.Addr())
			}
		}
		cards = append(cards, c)
	}
	return choose(cards, out)
}

// card est une carte réseau, réelle ou virtuelle.
type card struct {
	name  string
	flags net.Flags
	ips   []netip.Addr
}

// virtual reconnaît les cartes créées par Docker, un VPN ou une machine virtuelle :
// un téléphone ne peut pas les joindre.
var virtual = regexp.MustCompile(`(?i)^(docker|podman|br-|bridge|veth|virbr|lxc|lxd|cni|flannel|vmnet|vmenet|vnic|vboxnet|tap|tun|wg|zt)|virtualbox|vmware|vethernet|hyper-v`)

func choose(cards []card, out netip.Addr) []netip.Addr {
	var found []netip.Addr
	for _, c := range cards {
		// Une carte Wi-Fi ou Ethernet sait diffuser ; un tunnel VPN, non.
		if c.flags&net.FlagUp == 0 || c.flags&net.FlagBroadcast == 0 || c.flags&net.FlagPointToPoint != 0 {
			continue
		}
		for _, ip := range c.ips {
			switch {
			case !ip.Is4() || !ip.IsPrivate():
			case ip == out:
				found = slices.Insert(found, 0, ip)
			case !virtual.MatchString(c.name):
				found = append(found, ip)
			}
		}
	}
	return found
}

// outgoing renvoie l'adresse par laquelle cet appareil accède à Internet : c'est
// celle de la carte reliée à la box. Rien n'est envoyé : en UDP, « se connecter »
// choisit seulement une route. L'adresse visée est réservée aux documentations.
func outgoing() netip.Addr {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return netip.Addr{}
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
}
