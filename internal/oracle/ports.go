package oracle

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrNotHere = errors.New("that server is not in this account")
	ErrFull    = errors.New("the server already has five groups")
	ErrNotOurs = errors.New("that rule was not made by Kumo")
	ErrSSH     = errors.New("that rule may be the way into the server")
)

const mark = "kumo"

type portRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}
type ports struct {
	Destination *portRange `json:"destinationPortRange,omitempty"`
	Source      *portRange `json:"sourcePortRange,omitempty"`
}
type rule struct {
	ID          string `json:"id,omitempty"`
	Description string `json:"description,omitempty"`
	Direction   string `json:"direction,omitempty"`
	Protocol    string `json:"protocol"`
	Source      string `json:"source"`
	SourceType  string `json:"sourceType,omitempty"`
	Stateless   bool   `json:"isStateless"`
	TCP         *ports `json:"tcpOptions,omitempty"`
	UDP         *ports `json:"udpOptions,omitempty"`
}
type card struct {
	ID            string   `json:"id"`
	CompartmentID string   `json:"compartmentId"`
	SubnetID      string   `json:"subnetId"`
	Groups        []string `json:"nsgIds"`
	etag          string
}
type subnet struct {
	VCN   string   `json:"vcnId"`
	Lists []string `json:"securityListIds"`
}
type group struct {
	ID    string `json:"id"`
	Name  string `json:"displayName"`
	State string `json:"lifecycleState"`
}

func in(r rule) model.CloudRule {
	out := model.CloudRule{From: r.Source}
	if r.Source == "0.0.0.0/0" || r.Source == "::/0" {
		out.From = ""
	}
	out.V6 = strings.Contains(r.Source, ":")
	var p *ports
	switch r.Protocol {
	case "6":
		out.Proto, p = "tcp", r.TCP
	case "17":
		out.Proto, p = "udp", r.UDP
	case "all":
		out.Proto = ""
	default:
		out.Proto = "other"
	}
	if p != nil && p.Destination != nil {
		out.Port = strconv.Itoa(p.Destination.Min)
		if p.Destination.Max != p.Destination.Min {
			out.Port += ":" + strconv.Itoa(p.Destination.Max)
		}
	}
	return out
}

// find follows the public address of the server to its network card.
func (c *Client) find(ctx context.Context, host string) (card, subnet, error) {
	var v card
	var s subnet
	address, e := publicIP(ctx, host)
	if e != nil {
		return v, s, e
	}
	var public struct {
		Entity string `json:"assignedEntityId"`
		Type   string `json:"assignedEntityType"`
	}
	if _, e = c.call(ctx, http.MethodPost, "/publicIps/actions/getByIpAddress", nil, map[string]string{"ipAddress": address}, &public, ""); e != nil {
		if errors.Is(e, ErrDenied) {
			e = ErrNotHere
		}
		return v, s, e
	}
	if !strings.HasPrefix(public.Entity, "ocid1.privateip.") {
		return v, s, ErrNotHere // of a NAT gateway or a load balancer
	}
	var private struct {
		VNIC string `json:"vnicId"`
	}
	if _, e = c.call(ctx, http.MethodGet, "/privateIps/"+url.PathEscape(public.Entity), nil, nil, &private, ""); e != nil {
		return v, s, e
	}
	header, e := c.call(ctx, http.MethodGet, "/vnics/"+url.PathEscape(private.VNIC), nil, nil, &v, "")
	if e != nil {
		return v, s, e
	}
	v.etag = header.Get("Etag")
	_, e = c.call(ctx, http.MethodGet, "/subnets/"+url.PathEscape(v.SubnetID), nil, nil, &s, "")
	return v, s, e
}

func publicIP(ctx context.Context, host string) (string, error) {
	if ip, e := netip.ParseAddr(host); e == nil {
		return ip.Unmap().String(), nil
	}
	list, e := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if e != nil || len(list) == 0 {
		return "", ErrNotHere
	}
	return list[0].Unmap().String(), nil
}

// groupName is one for each network card: with a shared one, opening a port for
// a server would open it for the others.
func groupName(v card) string { return mark + "-" + v.ID[max(0, len(v.ID)-12):] }

func (c *Client) groupRules(ctx context.Context, id string) ([]rule, error) {
	all, page := []rule{}, ""
	for range 20 {
		q := url.Values{"direction": {"INGRESS"}, "limit": {"100"}}
		if page != "" {
			q.Set("page", page)
		}
		var part []rule
		header, e := c.call(ctx, http.MethodGet, "/networkSecurityGroups/"+url.PathEscape(id)+"/securityRules", q, nil, &part, "")
		if e != nil {
			return nil, e
		}
		all = append(all, part...)
		if page = header.Get("Opc-Next-Page"); page == "" {
			break
		}
	}
	return all, nil
}

// own returns the group made by Kumo for this card, if there is one.
func (c *Client) own(ctx context.Context, v card, s subnet) (*group, error) {
	var list []group
	q := url.Values{"compartmentId": {v.CompartmentID}, "vcnId": {s.VCN}, "displayName": {groupName(v)}}
	if _, e := c.call(ctx, http.MethodGet, "/networkSecurityGroups", q, nil, &list, ""); e != nil {
		return nil, e
	}
	for _, g := range list {
		if g.Name == groupName(v) && (g.State == "AVAILABLE" || g.State == "PROVISIONING") {
			return &g, nil
		}
	}
	return nil, nil
}

type view struct {
	card   card
	subnet subnet
	group  *group
	rules  []model.CloudRule
}

func (c *Client) look(ctx context.Context, host string) (out view, e error) {
	if out.card, out.subnet, e = c.find(ctx, host); e != nil {
		return
	}
	out.rules = []model.CloudRule{}
	for _, id := range out.subnet.Lists {
		var list struct {
			Rules []rule `json:"ingressSecurityRules"`
		}
		if _, e = c.call(ctx, http.MethodGet, "/securityLists/"+url.PathEscape(id), nil, nil, &list, ""); e != nil {
			return
		}
		for _, r := range list.Rules {
			out.rules = append(out.rules, in(r))
		}
	}
	if out.group, e = c.own(ctx, out.card, out.subnet); e != nil {
		return
	}
	for _, id := range out.card.Groups {
		var list []rule
		if list, e = c.groupRules(ctx, id); e != nil {
			return
		}
		for _, r := range list {
			x := in(r)
			if out.group != nil && id == out.group.ID && r.Description == mark {
				x.ID = r.ID
			}
			out.rules = append(out.rules, x)
		}
	}
	return
}

// Check asks for an address that nobody has. Any answer but a refusal of the
// key proves that the account works; permissions show later, with a server.
func (c *Client) Check(ctx context.Context) error {
	_, e := c.call(ctx, http.MethodPost, "/publicIps/actions/getByIpAddress", nil, map[string]string{"ipAddress": "192.0.2.1"}, nil, "")
	if errors.Is(e, ErrDenied) || errors.Is(e, ErrRejected) {
		return nil
	}
	return e
}

// Rules tells what Oracle lets in to a server.
func (c *Client) Rules(ctx context.Context, host string) ([]model.CloudRule, error) {
	v, e := c.look(ctx, host)
	return v.rules, e
}

// Open adds a rule in a group of its own. The security lists of the subnet,
// where SSH is usually open, are only read.
func (c *Client) Open(ctx context.Context, host string, want model.FirewallRule) ([]model.CloudRule, error) {
	v, e := c.look(ctx, host)
	if e != nil {
		return nil, e
	}
	from, e := network(want.From)
	if e != nil {
		return nil, e
	}
	for _, r := range v.rules {
		if r.Port == want.Port && r.Proto == want.Proto && r.From == shown(from) {
			return v.rules, nil
		}
	}
	low, high, ranged := strings.Cut(want.Port, ":")
	r := rule{Description: mark, Direction: "INGRESS", Source: from, SourceType: "CIDR_BLOCK"}
	var p portRange
	p.Min, _ = strconv.Atoi(low)
	if p.Max = p.Min; ranged {
		p.Max, _ = strconv.Atoi(high)
	}
	switch want.Proto {
	case "tcp":
		r.Protocol, r.TCP = "6", &ports{Destination: &p}
	case "udp":
		r.Protocol, r.UDP = "17", &ports{Destination: &p}
	default:
		return nil, ErrRejected
	}
	g := v.group
	attached := g != nil && slices.Contains(v.card.Groups, g.ID)
	if !attached && len(v.card.Groups) >= 5 {
		return nil, ErrFull
	}
	if g == nil {
		g = &group{}
		in := map[string]string{"compartmentId": v.card.CompartmentID, "vcnId": v.subnet.VCN, "displayName": groupName(v.card)}
		if _, e = c.call(ctx, http.MethodPost, "/networkSecurityGroups", nil, in, g, ""); e != nil {
			return nil, e
		}
	}
	for try := 0; g.State != "AVAILABLE" && try < 10; try++ {
		select {
		case <-ctx.Done():
			return nil, ErrOffline
		case <-time.After(c.wait):
		}
		if _, e = c.call(ctx, http.MethodGet, "/networkSecurityGroups/"+url.PathEscape(g.ID), nil, nil, g, ""); e != nil {
			return nil, e
		}
	}
	// A group that was left apart from the card can already have the rule.
	present := false
	if !attached {
		list, e := c.groupRules(ctx, g.ID)
		if e != nil {
			return nil, e
		}
		for _, x := range list {
			present = present || in(x) == in(r)
		}
	}
	if !present {
		if _, e = c.call(ctx, http.MethodPost, "/networkSecurityGroups/"+url.PathEscape(g.ID)+"/actions/addSecurityRules", nil, map[string][]rule{"securityRules": {r}}, nil, ""); e != nil {
			return nil, e
		}
	}
	if !attached {
		// The whole list is sent, so nobody may have changed it since.
		if _, e = c.call(ctx, http.MethodPut, "/vnics/"+url.PathEscape(v.card.ID), nil, map[string][]string{"nsgIds": append(slices.Clone(v.card.Groups), g.ID)}, nil, v.card.etag); e != nil {
			return nil, e
		}
	}
	return c.Rules(ctx, host)
}

// Close removes a rule that Kumo made. The empty group stays for the next one.
func (c *Client) Close(ctx context.Context, host, id string, ssh int) ([]model.CloudRule, error) {
	v, e := c.look(ctx, host)
	if e != nil {
		return nil, e
	}
	if v.group == nil || id == "" || !slices.ContainsFunc(v.rules, func(r model.CloudRule) bool { return r.ID == id }) {
		return nil, ErrNotOurs
	}
	for _, r := range v.rules {
		low, high, ranged := strings.Cut(r.Port, ":")
		a, _ := strconv.Atoi(low)
		b := a
		if ranged {
			b, _ = strconv.Atoi(high)
		}
		if r.ID == id && r.Proto != "udp" && a <= ssh && ssh <= b {
			return nil, ErrSSH
		}
	}
	if _, e = c.call(ctx, http.MethodPost, "/networkSecurityGroups/"+url.PathEscape(v.group.ID)+"/actions/removeSecurityRules", nil, map[string][]string{"securityRuleIds": {id}}, nil, ""); e != nil {
		return nil, e
	}
	return c.Rules(ctx, host)
}

// network writes the origin as a network without loose bits, as Oracle wants.
func network(from string) (string, error) {
	if from == "" {
		return "0.0.0.0/0", nil
	}
	if ip, e := netip.ParseAddr(from); e == nil {
		return netip.PrefixFrom(ip, ip.BitLen()).String(), nil
	}
	p, e := netip.ParsePrefix(from)
	if e != nil {
		return "", ErrRejected
	}
	return p.Masked().String(), nil
}
func shown(network string) string {
	if network == "0.0.0.0/0" || network == "::/0" {
		return ""
	}
	return network
}
