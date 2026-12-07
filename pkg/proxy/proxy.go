// Package proxy forwards requests to the GitHub Pages site so visitors
// only ever see the public host (cobin.io).
package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
)

// New returns a reverse proxy to upstream (e.g. https://cbluth.github.io).
func New(upstream string) (http.Handler, error) {
	target, err := url.Parse(upstream)
	if err != nil {
		return nil, err
	}
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = target.Host
		},
		// GitHub redirects (e.g. /dir → /dir/) point at its own host;
		// make them relative so the browser stays on cobin.io.
		ModifyResponse: func(resp *http.Response) error {
			if loc, err := resp.Location(); err == nil && loc.Host == target.Host {
				rel := &url.URL{Path: loc.Path, RawPath: loc.RawPath, RawQuery: loc.RawQuery, Fragment: loc.Fragment}
				resp.Header.Set("Location", rel.String())
			}
			return nil
		},
	}, nil
}
