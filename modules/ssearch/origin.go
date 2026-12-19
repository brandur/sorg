package ssearch

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
)

// OriginSecretHeader is the header CloudFront adds to every request it sends
// to a search API origin that isn't a Lambda (which is protected by origin
// access control instead). Requests without a matching value didn't come
// through CloudFront, and are rejected.
const OriginSecretHeader = "X-Origin-Secret"

// ParseOriginSecrets splits a comma-separated list of secrets, as found in
// SEARCH_ORIGIN_SECRETS, dropping whitespace and empty entries. More than one
// is accepted so that a secret can be rotated without downtime: add the new
// one, move CloudFront to it, then remove the old one.
func ParseOriginSecrets(s string) []string {
	var secrets []string
	for secret := range strings.SplitSeq(s, ",") {
		if secret = strings.TrimSpace(secret); secret != "" {
			secrets = append(secrets, secret)
		}
	}
	return secrets
}

// RequireOriginSecret wraps next so that it only serves requests carrying one
// of secrets in OriginSecretHeader. Others get a 403. If secrets is empty,
// next is returned as is.
func RequireOriginSecret(secrets []string, next http.Handler) http.Handler {
	if len(secrets) == 0 {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !originSecretMatches(secrets, r.Header.Get(OriginSecretHeader)) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "forbidden"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// originSecretMatches compares in constant time, and checks every secret
// rather than returning at the first match, so that timing reveals nothing
// about which secret matched or how much of one did.
func originSecretMatches(secrets []string, got string) bool {
	if got == "" {
		return false
	}
	match := 0
	for _, secret := range secrets {
		match |= subtle.ConstantTimeCompare([]byte(secret), []byte(got))
	}
	return match == 1
}
