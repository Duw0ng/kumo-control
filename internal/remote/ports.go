package remote

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

type rawPort struct {
	IP                      string
	PrivatePort, PublicPort int
	Type                    string
}

// Deduplicate mappings across IPv4/IPv6 while retaining every address. Merge
// consecutive mappings only when both endpoints advance and addresses/protocol
// match. An all-interface binding is not proof of Internet reachability.
func groupPorts(raw []rawPort) []model.PortRange {
	type key struct {
		private, public int
		protocol        string
	}
	m := map[key]map[string]bool{}
	for _, p := range raw {
		if p.PrivatePort < 1 || p.PrivatePort > 65535 || p.PublicPort < 0 || p.PublicPort > 65535 {
			continue
		}
		k := key{p.PrivatePort, p.PublicPort, strings.ToLower(p.Type)}
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		if p.PublicPort > 0 {
			if addr, e := netip.ParseAddr(p.IP); e == nil {
				m[k][addr.String()] = true
			} else if p.IP != "" {
				m[k][cleanReason(p.IP)] = true
			}
		}
	}
	items := []model.PortRange{}
	for k, addresses := range m {
		r := model.PortRange{Protocol: k.protocol, PrivateStart: k.private, PrivateEnd: k.private, PublicStart: k.public, PublicEnd: k.public, Addresses: []string{}}
		for a := range addresses {
			r.Addresses = append(r.Addresses, a)
			if ip, e := netip.ParseAddr(a); e == nil && ip.IsUnspecified() {
				r.AllInterfaces = true
			}
		}
		sort.Strings(r.Addresses)
		items = append(items, r)
	}
	signature := func(r model.PortRange) string {
		return r.Protocol + "|" + strings.Join(r.Addresses, ",") + fmt.Sprintf("|%t", r.PublicStart > 0)
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		sa, sb := signature(a), signature(b)
		if sa != sb {
			return sa < sb
		}
		if a.PrivateStart != b.PrivateStart {
			return a.PrivateStart < b.PrivateStart
		}
		return a.PublicStart < b.PublicStart
	})
	out := []model.PortRange{}
	for _, r := range items {
		if len(out) > 0 {
			last := &out[len(out)-1]
			if signature(*last) == signature(r) && last.PrivateEnd+1 == r.PrivateStart && (last.PublicStart == 0 || last.PublicEnd+1 == r.PublicStart) {
				last.PrivateEnd = r.PrivateEnd
				last.PublicEnd = r.PublicEnd
				continue
			}
		}
		out = append(out, r)
	}
	// Published ports first: they are the reachable ones and must not be hidden
	// behind container-only ports. Then a stable numerical order.
	sort.SliceStable(out, func(i, j int) bool {
		if pi, pj := out[i].PublicStart > 0, out[j].PublicStart > 0; pi != pj {
			return pi
		}
		// A wide range says more than a single port; show it first.
		if wi, wj := out[i].PrivateEnd-out[i].PrivateStart, out[j].PrivateEnd-out[j].PrivateStart; wi != wj {
			return wi > wj
		}
		if out[i].PrivateStart != out[j].PrivateStart {
			return out[i].PrivateStart < out[j].PrivateStart
		}
		return out[i].PublicStart < out[j].PublicStart
	})
	return out
}
func rangeLabel(a, b int) string {
	if a == b {
		return fmt.Sprint(a)
	}
	return fmt.Sprintf("%d-%d", a, b)
}
func legacyPorts(ranges []model.PortRange) []string {
	out := []string{}
	for _, r := range ranges {
		label := rangeLabel(r.PrivateStart, r.PrivateEnd) + "/" + r.Protocol
		if r.PublicStart > 0 {
			label = rangeLabel(r.PublicStart, r.PublicEnd) + " → " + label
			if len(r.Addresses) > 0 {
				label = strings.Join(r.Addresses, ", ") + " · " + label
			}
		}
		out = append(out, label)
	}
	return out
}
