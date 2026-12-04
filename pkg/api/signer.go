package api

import (
	"context"
	"crypto/ed25519"
	"net/http"
)

type signerKey struct{}

func withSigner(ctx context.Context, key ed25519.PublicKey) context.Context {
	return context.WithValue(ctx, signerKey{}, key)
}

type browserCtx struct{}

func withBrowser(ctx context.Context) context.Context {
	return context.WithValue(ctx, browserCtx{}, true)
}

// fromBrowser reports whether r came with a browser session cookie, not a signature.
func fromBrowser(r *http.Request) bool {
	v, _ := r.Context().Value(browserCtx{}).(bool)
	return v
}

// signerFrom returns the key that signed r (only set inside signed routes).
func signerFrom(r *http.Request) ed25519.PublicKey {
	k, _ := r.Context().Value(signerKey{}).(ed25519.PublicKey)
	return k
}
