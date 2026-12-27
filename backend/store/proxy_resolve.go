package store

import "github.com/junzhoublog/timdft/backend/session"

// Resolver indexes the saved proxies for connection dialing (moved out of the
// App layer: pure store lookup, no App state involved). A nil store resolves
// nothing, mirroring the previous App-level nil guard.
func (s *ProxyStore) Resolver() (session.ProxyResolver, error) {
	if s == nil {
		return func(string) (session.SocksProxy, bool) { return session.SocksProxy{}, false }, nil
	}
	data, err := s.Load()
	if err != nil {
		return nil, err
	}
	index := make(map[string]session.Proxy, len(data.Proxies))
	for _, p := range data.Proxies {
		index[p.ID] = p
	}
	return func(id string) (session.SocksProxy, bool) {
		p, ok := index[id]
		if !ok || !p.IsActive() {
			return session.SocksProxy{}, false
		}
		return session.SocksProxy{Kind: p.Kind, Host: p.Host, Port: p.Port, User: p.User, Pass: p.Pass}, true
	}, nil
}

// DisabledName reports whether the referenced proxy exists but is toggled off,
// returning its name for logging (issue #749 semantics).
func (s *ProxyStore) DisabledName(id string) (string, bool) {
	if s == nil {
		return "", false
	}
	data, err := s.Load()
	if err != nil {
		return "", false
	}
	for _, p := range data.Proxies {
		if p.ID == id {
			return p.Name, !p.IsActive()
		}
	}
	return "", false
}
