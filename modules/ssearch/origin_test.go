package ssearch

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseOriginSecrets(t *testing.T) {
	require.Nil(t, ParseOriginSecrets(""))
	require.Nil(t, ParseOriginSecrets(" , "))
	require.Equal(t, []string{"a"}, ParseOriginSecrets("a"))
	require.Equal(t, []string{"a", "b"}, ParseOriginSecrets(" a, ,b ,"))
}

func TestRequireOriginSecret(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	serve := func(handler http.Handler, secret string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/search?q=postgres", nil)
		if secret != "" {
			req.Header.Set(OriginSecretHeader, secret)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	t.Run("NoSecretsConfigured", func(t *testing.T) {
		handler := RequireOriginSecret(nil, next)
		require.Equal(t, http.StatusTeapot, serve(handler, "").Code)
		require.Equal(t, http.StatusTeapot, serve(handler, "anything").Code)
	})

	t.Run("SecretsConfigured", func(t *testing.T) {
		handler := RequireOriginSecret([]string{"old-secret", "new-secret"}, next)

		require.Equal(t, http.StatusTeapot, serve(handler, "old-secret").Code)
		require.Equal(t, http.StatusTeapot, serve(handler, "new-secret").Code)

		for _, secret := range []string{"", "wrong", "old-secre", "old-secrett", "old-secret,new-secret"} {
			rec := serve(handler, secret)
			require.Equal(t, http.StatusForbidden, rec.Code, "secret %q", secret)
			require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			require.JSONEq(t, `{"error":"forbidden"}`, rec.Body.String())
		}
	})
}
