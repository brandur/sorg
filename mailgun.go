package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

// mailgunAPIBase is the base URL of Mailgun's API (the US region).
const mailgunAPIBase = "https://api.mailgun.net"

// mailgunMessage is an email to send through Mailgun.
type mailgunMessage struct {
	From    string
	HTML    string
	ReplyTo string
	Subject string
	Text    string
	To      string
}

// sendMailgun sends a message through Mailgun's messages API for domain,
// returning Mailgun's response message (like "Queued. Thank you.").
func sendMailgun(ctx context.Context, apiBase, apiKey, domain string, msg *mailgunMessage) (string, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, field := range [][2]string{
		{"from", msg.From},
		{"subject", msg.Subject},
		{"text", msg.Text},
		{"html", msg.HTML},
		{"to", msg.To},
		{"h:Reply-To", msg.ReplyTo},
	} {
		if field[1] == "" {
			continue
		}
		if err := form.WriteField(field[0], field[1]); err != nil {
			return "", fmt.Errorf("error writing Mailgun field %q: %w", field[0], err)
		}
	}
	if err := form.Close(); err != nil {
		return "", fmt.Errorf("error writing Mailgun request: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		apiBase+"/v3/"+domain+"/messages", &body)
	if err != nil {
		return "", fmt.Errorf("error building Mailgun request: %w", err)
	}
	req.SetBasicAuth("api", apiKey)
	req.Header.Set("Content-Type", form.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("error sending Mailgun request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("error reading Mailgun response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("mailgun returned status %d: %s", resp.StatusCode, bytes.TrimSpace(respBody))
	}

	var result struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("error decoding Mailgun response: %w", err)
	}
	return result.Message, nil
}
