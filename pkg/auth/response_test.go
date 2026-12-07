package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResponseSignature(t *testing.T) {
	pub, priv := key(t)
	r := httptest.NewRequest("GET", "https://cobin.io/api/x", nil)
	r.Header.Set(HeaderNonce, "n1")
	body := []byte(`{"ok":true}`)
	signedResp := func() *http.Response {
		h := http.Header{"Content-Type": {"application/json"}}
		SignResponse(h, priv, r, 200, body)
		return &http.Response{StatusCode: 200, Header: h}
	}

	got, err := VerifyResponse(signedResp(), body, "https://cobin.io", "n1")
	if err != nil || !got.Equal(pub) {
		t.Fatalf("got %v, %v", got, err)
	}

	cases := []struct {
		name          string
		mutate        func(*http.Response)
		body          string
		origin, nonce string
		want          error
	}{
		{"body", nil, `{"ok":false}`, "https://cobin.io", "n1", ErrResponseSig},
		{"status", func(r *http.Response) { r.StatusCode = 500 }, "", "https://cobin.io", "n1", ErrResponseSig},
		{"content type", func(r *http.Response) { r.Header.Set("Content-Type", "text/html") }, "", "https://cobin.io", "n1", ErrResponseSig},
		{"other request", nil, "", "https://cobin.io", "n2", ErrResponseSig},
		{"other origin", nil, "", "https://evil.example", "n1", ErrResponseSig},
		{"unsigned", func(r *http.Response) { r.Header.Del(HeaderServerSignature) }, "", "https://cobin.io", "n1", ErrUnsignedResponse},
		{"swapped key", func(r *http.Response) {
			other, _ := key(t)
			r.Header.Set(HeaderServerKey, FormatPublicKey(other))
		}, "", "https://cobin.io", "n1", ErrResponseSig},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := signedResp()
			if c.mutate != nil {
				c.mutate(resp)
			}
			b := body
			if c.body != "" {
				b = []byte(c.body)
			}
			if _, err := VerifyResponse(resp, b, c.origin, c.nonce); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}
