package auth

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// Every /api/ response is signed by the server's own key, so a client can check it
// came from the server unaltered, even through a TLS-terminating proxy. The signature covers:
//
//	cobin-api-v1-response \n origin \n request-nonce \n status \n content-type \n hex(sha256(body))
//
// request-nonce is the request's X-Api-Nonce (empty if none), which ties the
// response to that one request. The server's public key is sent alongside.
const (
	HeaderServerKey       = "X-Api-Server-Key"
	HeaderServerSignature = "X-Api-Server-Signature"
)

var (
	ErrUnsignedResponse = errors.New("response not signed by the server")
	ErrResponseSig      = errors.New("invalid response signature")
)

// ResponseMessage is the exact byte string a response signature covers.
func ResponseMessage(origin, nonce string, status int, contentType string, body []byte) []byte {
	sum := sha256.Sum256(body)
	return []byte(strings.Join([]string{
		Scheme + "-response", origin, nonce, strconv.Itoa(status), contentType, hex.EncodeToString(sum[:]),
	}, "\n"))
}

// SignResponse sets the server key and signature headers on h for a response to r.
func SignResponse(h http.Header, key ed25519.PrivateKey, r *http.Request, status int, body []byte) {
	nonce := r.Header.Get(HeaderNonce)
	if len(nonce) > 64 {
		nonce = ""
	}
	if r.Method == http.MethodHead {
		body = nil
	}
	msg := ResponseMessage(RequestOrigin(r), nonce, status, h.Get("Content-Type"), body)
	h.Set(HeaderServerKey, FormatPublicKey(key.Public().(ed25519.PublicKey)))
	h.Set(HeaderServerSignature, base64.StdEncoding.EncodeToString(ed25519.Sign(key, msg)))
}

// VerifyResponse checks resp's signature for the request sent to origin with nonce,
// and returns the server key that signed it. Deciding whether to trust that key is
// up to the caller.
func VerifyResponse(resp *http.Response, body []byte, origin, nonce string) (ed25519.PublicKey, error) {
	keyStr, sig64 := resp.Header.Get(HeaderServerKey), resp.Header.Get(HeaderServerSignature)
	if keyStr == "" || sig64 == "" {
		return nil, ErrUnsignedResponse
	}
	key, err := ParsePublicKey(keyStr)
	if err != nil {
		return nil, ErrResponseSig
	}
	sig, err := base64.StdEncoding.DecodeString(sig64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, ErrResponseSig
	}
	msg := ResponseMessage(origin, nonce, resp.StatusCode, resp.Header.Get("Content-Type"), body)
	if !ed25519.Verify(key, msg, sig) {
		return nil, ErrResponseSig
	}
	return key, nil
}

// ClientOrigin is the origin req is sent to, as signed in requests and responses.
func ClientOrigin(req *http.Request) string { return clientOrigin(req) }
