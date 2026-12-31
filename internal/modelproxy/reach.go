/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package modelproxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
)

// dialTimeout is how long one address of a model server gets to answer.
const dialTimeout = 10 * time.Second

// neverRanges are what no entry of the list reaches, whatever the install
// allows: the machine itself, and its cloud's metadata service, which hands
// out credentials.
var neverRanges = prefixes(
	"0.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "240.0.0.0/4",
	"::/128", "::1/128", "fe80::/10", "ff00::/8",
	"100.100.100.200/32", // Alibaba Cloud's metadata
	"168.63.129.16/32",   // Azure's WireServer
	"fd00:ec2::254/128",  // AWS's metadata over IPv6
)

// privateRanges are what an entry reaches only when the install allows it:
// the addresses the internet doesn't route, where a cluster's pods, services
// and nodes and a private network's machines are. They hold every range the
// agents' fence closes (internal/model, PrivateRanges and closableRanges),
// and IPv6's own and the tunnels that lead back to IPv4.
var privateRanges = prefixes(
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10",
	"192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
	"fc00::/7", "fec0::/10", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32", "2002::/16", "::/96",
)

// nat64 is the prefix under which an IPv6-only network reaches IPv4: the
// address in its last four bytes counts.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func prefixes(ranges ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ranges))
	for i, r := range ranges {
		out[i] = netip.MustParsePrefix(r)
	}
	return out
}

// hostPattern is a host's name, or *. and the end of one.
var hostPattern = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

// Reach is where the servers of the list may be: anywhere on the internet,
// and at the private addresses the install allows. The install's own
// upstreams (--upstream, --named-upstream) don't go through it.
type Reach struct {
	hosts  []string // names, or .<the end of one>
	ranges []netip.Prefix
	api    string // the API server's address or name, lower case

	lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	dial   func(ctx context.Context, network, address string) (net.Conn, error)
}

// NewReach returns the Reach of an install that allows the private addresses
// of allow, each an address (192.168.1.20), a range (192.168.1.0/24), a
// host's name (ollama.models.svc) or the end of one (*.models.svc). clusterAPI
// is the address of the cluster's API server, or its name, which some clouds
// give; no entry reaches it. Empty when there is none.
func NewReach(allow []string, clusterAPI string) (*Reach, error) {
	r := &Reach{
		api: strings.ToLower(clusterAPI),
		lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
		dial: (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext,
	}
	if api, err := netip.ParseAddr(clusterAPI); err == nil {
		r.api = api.Unmap().String()
	}
	for _, a := range allow {
		if addr, err := netip.ParseAddr(a); err == nil {
			r.ranges = append(r.ranges, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
			continue
		}
		if strings.Contains(a, "/") {
			block, err := netip.ParsePrefix(a)
			if err != nil || block.Masked() != block {
				return nil, fmt.Errorf("%q is not a range of addresses, such as 192.168.1.0/24", a)
			}
			r.ranges = append(r.ranges, block)
			continue
		}
		if !hostPattern.MatchString(a) {
			return nil, fmt.Errorf("%q is not an address, a range of them, a host's name or *. and the end of one", a)
		}
		r.hosts = append(r.hosts, strings.TrimPrefix(a, "*"))
	}
	return r, nil
}

// errRefused is an address an entry of the list may not reach.
type errRefused struct {
	host string
	addr netip.Addr
	// never means no setting of the install allows it.
	never bool
}

func (e errRefused) Error() string {
	if e.never {
		return fmt.Sprintf("%s is at %s: this machine, the cloud's metadata or the cluster's API, which no model server is",
			e.host, e.addr)
	}
	return fmt.Sprintf("%s is at %s, a private address the install doesn't allow (--allow-private)", e.host, e.addr)
}

// says is what a refusal tells the sandbox, which learns no address by it.
func (e errRefused) says() string {
	if e.never {
		return "Its address is this machine's, the cloud's metadata or the cluster's API, which no model server is."
	}
	return "It is on a private network. Whoever installed thopus allows that, in agents.modelProxy.privateServers."
}

// check refuses addr, which host resolved to, unless an entry may reach it.
func (r *Reach) check(host string, addr netip.Addr) error {
	addr = addr.Unmap().WithZone("")
	if nat64.Contains(addr) {
		b := addr.As16()
		addr = netip.AddrFrom4([4]byte(b[12:]))
	}
	in := func(block netip.Prefix) bool { return block.Contains(addr) }
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	switch {
	case !addr.IsValid() || slices.ContainsFunc(neverRanges, in) || r.isAPI(host, addr):
		return errRefused{host: host, addr: addr, never: true}
	case !slices.ContainsFunc(privateRanges, in) || slices.ContainsFunc(r.ranges, in):
		return nil
	case slices.ContainsFunc(r.hosts, func(allowed string) bool {
		return host == allowed || allowed[0] == '.' && strings.HasSuffix(host, allowed)
	}):
		return nil
	}
	return errRefused{host: host, addr: addr}
}

// isAPI reports whether host, which resolved to addr, is the cluster's API
// server: by what this pod was told, or by the name every cluster gives it.
func (r *Reach) isAPI(host string, addr netip.Addr) bool {
	return addr.String() == r.api || host == r.api && host != "" ||
		slices.Contains([]string{"kubernetes", "kubernetes.default"}, host) ||
		strings.HasPrefix(host, "kubernetes.default.svc")
}

// dialContext connects to address, a host and a port. It looks the name up
// itself and connects to an address it checked, so a name that answers
// otherwise a moment later leads nowhere else. One refused address refuses
// the name.
func (r *Reach) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addrs, err := r.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("%s has no address", host)
	}
	for _, addr := range addrs {
		if err := r.check(host, addr); err != nil {
			return nil, err
		}
	}
	var errs []error
	for _, addr := range addrs {
		conn, err := r.dial(ctx, network, net.JoinHostPort(addr.String(), port))
		if err == nil {
			return conn, nil
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}

// transport is http.DefaultTransport but that it connects through r, and
// through no proxy of the environment, behind which r would see the proxy's
// address and not the server's.
func (r *Reach) transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy, t.DialContext = nil, r.dialContext
	return t
}

// byUpstream sends a request for a server of the list through listed, and
// every other through own.
type byUpstream struct {
	own, listed http.RoundTripper
}

func (b byUpstream) RoundTrip(r *http.Request) (*http.Response, error) {
	if c, _ := r.Context().Value(credentialKey{}).(keyValue); c.named != nil && c.named.listed {
		return b.listed.RoundTrip(r)
	}
	return b.own.RoundTrip(r)
}
