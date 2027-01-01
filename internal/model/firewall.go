package model

// Firewall tells which ports the server itself lets in. Ports published by
// Docker skip it, and the provider may have another one outside.
type Firewall struct {
	Kind    string `json:"kind"` // ufw, iptables, firewalld, none, unknown
	Default string `json:"default"`
	Saved   bool   `json:"saved"` // survives a restart
	SSH     int    `json:"ssh"`   // the port Kumo comes through
	// There is none, but ufw is installed and Kumo can turn it on.
	CanEnable bool           `json:"canEnable"`
	Rules     []FirewallRule `json:"rules"`
}
type FirewallRule struct {
	Port    string `json:"port"` // number, range or empty: all
	Proto   string `json:"proto"`
	From    string `json:"from"` // empty: anywhere
	Action  string `json:"action"`
	V6      bool   `json:"v6"`
	Text    string `json:"text"`    // as the server writes it; identifies the rule
	Fixed   bool   `json:"fixed"`   // Kumo does not remove it
	Comment string `json:"comment"` // "kumo" when made here
}

// CloudRule is an opening in the network of the provider, outside the server.
type CloudRule struct {
	ID    string `json:"id,omitempty"` // only of the ones Kumo made and can remove
	Port  string `json:"port"`         // number, range or empty: all
	Proto string `json:"proto"`        // tcp, udp, other or empty: all
	From  string `json:"from"`         // empty: anywhere
	V6    bool   `json:"v6"`
}
