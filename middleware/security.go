package middleware

import (
	"crypto/rand"

	"go.laravel.com/vite"
	"go.laravel.com/web"
)

// SecurityHeaders lets pages run only the scripts that carry the request's nonce, and pins HTTPS once a page was served over it.
type SecurityHeaders struct{}

func (SecurityHeaders) Handle(r *web.Request, next web.Next) *web.Response {
	nonce := rand.Text()

	res := next(r.WithContext(vite.WithCSPNonce(r.Context(), nonce)))

	res.Header.Set("Content-Security-Policy", "script-src 'nonce-"+nonce+"' 'strict-dynamic'; object-src 'none'; base-uri 'none'; frame-ancestors 'self'")
	res.Header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if r.TLS != nil {
		res.Header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}

	return res
}
