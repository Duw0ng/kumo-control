// Package oracletest imitates the part of Oracle Cloud that Kumo uses. It is
// only for tests: it checks each signature and refuses what Oracle refuses.
package oracletest

import (
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Rule = map[string]any
type Group struct {
	ID, Name, State string
	Rules           []Rule
}

type Cloud struct {
	sync.Mutex
	Config, Key string // what the console would give
	IP          string
	List        []Rule // of the security list
	Groups      []*Group
	Attached    []string
	Deny        string // path that lacks a permission
	Race        bool   // somebody changes the card between reading and writing
	Log         []string
	public      *rsa.PublicKey
	account     string
	version     int
	next        int
}

const id = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func New(ip string) *Cloud {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	public, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	sum := md5.Sum(public)
	finger := strings.ReplaceAll(fmt.Sprintf("% x", sum[:]), " ", ":")
	private, _ := x509.MarshalPKCS8PrivateKey(key)
	user, tenancy := "ocid1.user.oc1.."+id, "ocid1.tenancy.oc1.."+id
	c := &Cloud{IP: ip, public: &key.PublicKey, account: tenancy + "/" + user + "/" + finger}
	c.Config = "[DEFAULT]\nuser=" + user + "\nfingerprint=" + finger + "\ntenancy=" + tenancy + "\nregion=sa-saopaulo-1\nkey_file=<path to your private keyfile> # TODO\n"
	c.Key = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})) + "OCI_API_KEY\n"
	c.List = []Rule{{"protocol": "6", "source": "0.0.0.0/0", "sourceType": "CIDR_BLOCK", "isStateless": false, "tcpOptions": Rule{"destinationPortRange": Rule{"min": 22, "max": 22}}}, {"protocol": "1", "source": "10.0.0.0/16", "isStateless": false}}
	return c
}

var parts = regexp.MustCompile(`(\w+)="([^"]*)"`)

func (c *Cloud) signed(r *http.Request, body []byte) bool {
	text, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Signature ")
	p := map[string]string{}
	for _, m := range parts.FindAllStringSubmatch(text, -1) {
		p[m[1]] = m[2]
	}
	at, e := http.ParseTime(r.Header.Get("Date"))
	if !ok || e != nil || time.Since(at).Abs() > 5*time.Minute || p["keyId"] != c.account || p["algorithm"] != "rsa-sha256" || p["version"] != "1" {
		return false
	}
	lines, seen := []string{}, map[string]bool{}
	for _, n := range strings.Fields(p["headers"]) {
		seen[n] = true
		switch n {
		case "(request-target)":
			lines = append(lines, n+": "+strings.ToLower(r.Method)+" "+r.RequestURI)
		case "host":
			lines = append(lines, "host: "+r.Host)
		case "content-length":
			lines = append(lines, fmt.Sprintf("content-length: %d", r.ContentLength))
		default:
			lines = append(lines, n+": "+r.Header.Get(n))
		}
	}
	need := []string{"date", "(request-target)", "host"}
	if r.Method == "POST" || r.Method == "PUT" {
		need = append(need, "content-length", "content-type", "x-content-sha256")
		sum := sha256.Sum256(body)
		if r.Header.Get("X-Content-Sha256") != base64.StdEncoding.EncodeToString(sum[:]) {
			return false
		}
	}
	for _, n := range need {
		if !seen[n] {
			return false
		}
	}
	signature, e := base64.StdEncoding.DecodeString(p["signature"])
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return e == nil && rsa.VerifyPKCS1v15(c.public, crypto.SHA256, sum[:], signature) == nil
}

func (c *Cloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c.Lock()
	defer c.Unlock()
	fail := func(status int, code string) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(Rule{"code": code, "message": "said by Oracle"})
	}
	if !c.signed(r, body) {
		fail(401, "NotAuthenticated")
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, "/20160918")
	c.Log = append(c.Log, r.Method+" "+path)
	if !ok || c.Deny != "" && strings.HasPrefix(r.Method+" "+path, c.Deny) {
		fail(404, "NotAuthorizedOrNotFound")
		return
	}
	in := Rule{}
	if len(body) > 0 && json.Unmarshal(body, &in) != nil {
		fail(400, "InvalidParameter")
		return
	}
	vnic, private, subnet, vcn := "ocid1.vnic.oc1.sa-saopaulo-1."+id+"card", "ocid1.privateip.oc1.sa-saopaulo-1."+id, "ocid1.subnet.oc1.sa-saopaulo-1."+id, "ocid1.vcn.oc1.sa-saopaulo-1."+id
	group := func() *Group {
		for _, g := range c.Groups {
			if strings.HasPrefix(path, "/networkSecurityGroups/"+g.ID) {
				return g
			}
		}
		return nil
	}
	show := func(g *Group) Rule { return Rule{"id": g.ID, "displayName": g.Name, "lifecycleState": g.State} }
	switch request := r.Method + " " + path; {
	case request == "POST /publicIps/actions/getByIpAddress" && in["ipAddress"] == c.IP:
		json.NewEncoder(w).Encode(Rule{"assignedEntityId": private, "assignedEntityType": "PRIVATE_IP"})
	case request == "GET /privateIps/"+private:
		json.NewEncoder(w).Encode(Rule{"vnicId": vnic})
	case request == "GET /vnics/"+vnic:
		w.Header().Set("Etag", fmt.Sprint("v", c.version))
		json.NewEncoder(w).Encode(Rule{"id": vnic, "compartmentId": "ocid1.tenancy.oc1.." + id, "subnetId": subnet, "nsgIds": c.Attached})
	case request == "PUT /vnics/"+vnic:
		if c.Race {
			c.version++
			c.Race = false
		}
		if r.Header.Get("If-Match") != fmt.Sprint("v", c.version) {
			fail(412, "NoEtagMatch")
			return
		}
		list := []string{}
		for _, x := range in["nsgIds"].([]any) {
			list = append(list, x.(string))
		}
		if len(list) > 5 {
			fail(400, "LimitExceeded")
			return
		}
		c.Attached = list
		c.version++
		json.NewEncoder(w).Encode(Rule{"id": vnic})
	case request == "GET /subnets/"+subnet:
		json.NewEncoder(w).Encode(Rule{"vcnId": vcn, "securityListIds": []string{"ocid1.securitylist.oc1.x." + id}})
	case strings.HasPrefix(request, "GET /securityLists/"):
		json.NewEncoder(w).Encode(Rule{"ingressSecurityRules": c.List})
	case request == "GET /networkSecurityGroups":
		out := []Rule{}
		for _, g := range c.Groups {
			if g.Name == r.URL.Query().Get("displayName") && r.URL.Query().Get("vcnId") == vcn && r.URL.Query().Get("compartmentId") != "" {
				out = append(out, show(g))
			}
		}
		json.NewEncoder(w).Encode(out)
	case request == "POST /networkSecurityGroups":
		c.next++
		g := &Group{ID: fmt.Sprintf("ocid1.networksecuritygroup.oc1.x.%s%d", id, c.next), Name: in["displayName"].(string), State: "PROVISIONING"}
		c.Groups = append(c.Groups, g)
		json.NewEncoder(w).Encode(show(g))
	case group() == nil:
		fail(404, "NotAuthorizedOrNotFound")
	case r.Method == "GET" && strings.HasSuffix(path, "/securityRules"):
		// One at a time, to see that the pages are followed.
		at, rules := 0, group().Rules
		fmt.Sscan(r.URL.Query().Get("page"), &at)
		if at+1 < len(rules) {
			w.Header().Set("Opc-Next-Page", fmt.Sprint(at+1))
		}
		json.NewEncoder(w).Encode(rules[min(at, len(rules)):min(at+1, len(rules))])
	case r.Method == "GET":
		group().State = "AVAILABLE"
		json.NewEncoder(w).Encode(show(group()))
	case strings.HasSuffix(path, "/actions/addSecurityRules"):
		g := group()
		for _, x := range in["securityRules"].([]any) {
			n := x.(Rule)
			if g.State != "AVAILABLE" || n["direction"] != "INGRESS" || n["sourceType"] != "CIDR_BLOCK" || n["protocol"] != "6" && n["protocol"] != "17" {
				fail(409, "IncorrectState")
				return
			}
			c.next++
			n["id"] = fmt.Sprintf("%06X", c.next)
			g.Rules = append(g.Rules, n)
		}
		json.NewEncoder(w).Encode(Rule{"securityRules": g.Rules})
	case strings.HasSuffix(path, "/actions/removeSecurityRules"):
		g, left := group(), []Rule{}
		for _, x := range g.Rules {
			if x["id"] != in["securityRuleIds"].([]any)[0] {
				left = append(left, x)
			}
		}
		g.Rules = left
		w.WriteHeader(204)
	default:
		fail(404, "NotAuthorizedOrNotFound")
	}
}
