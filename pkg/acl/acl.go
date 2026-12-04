// Package acl decides what a verified key may do: each principal (a key, local or from
// a federated site) has rules "METHOD PATH". METHOD is a method or "*"; PATH is exact,
// or a prefix ending in "*". HEAD counts as GET.
//
//	"* *"                 everything (the built-in admin role)
//	"GET /api/whoami"     one route
//	"* /api/files/pub/*"  anything under a prefix
package acl

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// Admin is the built-in role that may do everything.
const Admin = "admin"

// Rule allows one method (or "*") on a path or path prefix.
type Rule struct {
	Method string // upper case, or "*"
	Path   string // exact, or a prefix ending in "*", or "*"
}

// ParseRule parses "METHOD PATH".
func ParseRule(s string) (Rule, error) {
	f := strings.Fields(s)
	if len(f) != 2 || (f[1] != "*" && !strings.HasPrefix(f[1], "/")) {
		return Rule{}, fmt.Errorf("rule %q: want \"METHOD PATH\", e.g. \"GET /api/files/*\"", s)
	}
	return Rule{Method: strings.ToUpper(f[0]), Path: f[1]}, nil
}

func (r Rule) String() string { return r.Method + " " + r.Path }

// Allows reports whether r covers method on path.
func (r Rule) Allows(method, path string) bool {
	if method == http.MethodHead {
		method = http.MethodGet
	}
	if r.Method != "*" && r.Method != method {
		return false
	}
	if prefix, ok := strings.CutSuffix(r.Path, "*"); ok {
		return strings.HasPrefix(path, prefix)
	}
	return r.Path == path
}

// Roles maps role names to rules; Admin is always "* *".
type Roles map[string][]Rule

// ParseRoles parses role definitions ({"reader": ["GET /api/files*"]}); defining Admin is an error.
func ParseRoles(defs map[string][]string) (Roles, error) {
	roles := Roles{Admin: {{Method: "*", Path: "*"}}}
	for name, rules := range defs {
		if name == Admin {
			return nil, fmt.Errorf("role %q is built in", Admin)
		}
		for _, s := range rules {
			r, err := ParseRule(s)
			if err != nil {
				return nil, fmt.Errorf("role %q: %w", name, err)
			}
			roles[name] = append(roles[name], r)
		}
	}
	return roles, nil
}

// Rules expands role names plus extra rules ("allow") into one list.
func (rs Roles) Rules(roles, allow []string) ([]Rule, error) {
	var out []Rule
	for _, name := range roles {
		r, ok := rs[name]
		if !ok {
			return nil, fmt.Errorf("unknown role %q", name)
		}
		out = append(out, r...)
	}
	for _, s := range allow {
		r, err := ParseRule(s)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// Principal is a key and what it may do.
type Principal struct {
	Key   ed25519.PublicKey
	Label string   // e.g. "laptop"
	Site  string   // origin of the site that vouches for it; "" for local keys
	Roles []string // for display
	Rules []Rule
}

// Allows reports whether any of p's rules covers method on path.
func (p *Principal) Allows(method, path string) bool {
	return slices.ContainsFunc(p.Rules, func(r Rule) bool { return r.Allows(method, path) })
}

// Name is "label" for local keys, "label@site" (or "key@site") for federated ones.
func (p *Principal) Name() string {
	name := p.Label
	if p.Site != "" {
		if name == "" {
			name = base64.StdEncoding.EncodeToString(p.Key)[:8]
		}
		name += "@" + p.Site
	}
	return name
}

// Policy is the set of known principals: local ones, fixed at start, and each
// federated site's, replaced whenever that site's document is refreshed.
type Policy struct {
	mu    sync.RWMutex
	local []*Principal
	sites map[string][]*Principal
}

// NewPolicy holds the local principals.
func NewPolicy(local []*Principal) *Policy {
	return &Policy{local: local, sites: map[string][]*Principal{}}
}

// SetSite replaces the principals site vouches for (nil removes them).
// A key that is also local keeps its local rules.
func (p *Policy) SetSite(site string, principals []*Principal) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if principals == nil {
		delete(p.sites, site)
		return
	}
	p.sites[site] = principals
}

// Lookup returns key's principal, local first, or nil.
func (p *Policy) Lookup(key ed25519.PublicKey) *Principal {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, pr := range p.local {
		if pr.Key.Equal(key) {
			return pr
		}
	}
	for _, list := range p.sites {
		for _, pr := range list {
			if pr.Key.Equal(key) {
				return pr
			}
		}
	}
	return nil
}

// Keys lists every known key (for the signature verifier).
func (p *Policy) Keys() []ed25519.PublicKey {
	p.mu.RLock()
	defer p.mu.RUnlock()
	var keys []ed25519.PublicKey
	for _, pr := range p.local {
		keys = append(keys, pr.Key)
	}
	for _, list := range p.sites {
		for _, pr := range list {
			keys = append(keys, pr.Key)
		}
	}
	return keys
}

// Local returns the local principals that have role.
func (p *Policy) Local(role string) []*Principal {
	var out []*Principal
	for _, pr := range p.local {
		if slices.Contains(pr.Roles, role) {
			out = append(out, pr)
		}
	}
	return out
}
