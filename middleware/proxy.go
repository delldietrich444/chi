package middleware

import (
	"net/http"
)

// ProxyHeaders is a middleware that sets the X-Forwarded-Host header
// to the original Host header value, ensuring ports and IPv6 addresses are preserved.
func ProxyHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Forwarded-Host") == "" {
			r.Header.Set("X-Forwarded-Host", r.Host)
		}
		next.ServeHTTP(w, r)
	})
}