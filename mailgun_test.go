package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSendMailgun(t *testing.T) {
	t.Parallel()

	msg := &mailgunMessage{
		From:    "Brandur <list@list.brandur.org>",
		HTML:    "<p>Hello</p>",
		ReplyTo: "brandur@brandur.org",
		Subject: "Nanoglyph 049 — Paradise",
		Text:    "Hello",
		To:      "brandur@brandur.org",
	}

	t.Run("Sends", func(t *testing.T) {
		t.Parallel()

		var received *http.Request
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			received = r
			fmt.Fprint(w, `{"id":"<x@list.brandur.org>","message":"Queued. Thank you."}`)
		}))
		defer server.Close()

		resp, err := sendMailgun(context.Background(), server.URL, "key-123", "list.brandur.org", msg)
		require.NoError(t, err)
		require.Equal(t, "Queued. Thank you.", resp)

		require.Equal(t, http.MethodPost, received.Method)
		require.Equal(t, "/v3/list.brandur.org/messages", received.URL.Path)

		user, pass, ok := received.BasicAuth()
		require.True(t, ok)
		require.Equal(t, "api", user)
		require.Equal(t, "key-123", pass)

		require.Equal(t, map[string][]string{
			"from":       {msg.From},
			"h:Reply-To": {msg.ReplyTo},
			"html":       {msg.HTML},
			"subject":    {msg.Subject},
			"text":       {msg.Text},
			"to":         {msg.To},
		}, received.MultipartForm.Value)
	})

	t.Run("ErrorStatus", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"message":"Invalid private key"}`, http.StatusUnauthorized)
		}))
		defer server.Close()

		_, err := sendMailgun(context.Background(), server.URL, "bad", "list.brandur.org", msg)
		require.EqualError(t, err, `mailgun returned status 401: {"message":"Invalid private key"}`)
	})
}
