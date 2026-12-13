package github

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const manifestLimit = 10 * time.Second

// CreatedApp is what GitHub gives back for a manifest: everything gc needs to act as the app.
type CreatedApp struct {
	ID            string
	Slug          string
	PrivateKey    string
	WebhookSecret string
}

// ConvertManifest exchanges the code GitHub sent back after creating the app from a manifest.
func (c *Client) ConvertManifest(ctx context.Context, code string) (CreatedApp, error) {
	ctx, cancel := context.WithTimeout(ctx, manifestLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/app-manifests/"+url.PathEscape(code)+"/conversions", nil)
	if err != nil {
		return CreatedApp{}, err
	}
	req.Close = true
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return CreatedApp{}, unanswered(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return CreatedApp{}, fmt.Errorf("%w: answered %d", ErrFailed, resp.StatusCode)
	}
	var answer struct {
		ID            json.Number `json:"id"`
		Slug          string      `json:"slug"`
		PEM           string      `json:"pem"`
		WebhookSecret string      `json:"webhook_secret"`
	}
	decoder := json.NewDecoder(resp.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&answer); err != nil {
		return CreatedApp{}, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	id, err := strconv.ParseInt(answer.ID.String(), 10, 64)
	if err != nil || id <= 0 || answer.Slug == "" || answer.PEM == "" || answer.WebhookSecret == "" {
		return CreatedApp{}, fmt.Errorf("%w: the answer misses part of the app", ErrFailed)
	}
	if _, err := ParsePrivateKey(answer.PEM); err != nil {
		return CreatedApp{}, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	return CreatedApp{ID: strconv.FormatInt(id, 10), Slug: answer.Slug, PrivateKey: answer.PEM, WebhookSecret: answer.WebhookSecret}, nil
}

// AppSlug checks the app's ID and private key with GitHub and returns the app's slug.
func (c *Client) AppSlug(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, manifestLimit)
	defer cancel()
	resp, err := c.send(ctx, http.MethodGet, c.apiURL+"/app", c.appToken(), nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "", ErrTokenRejected
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("%w: answered %d", ErrFailed, resp.StatusCode)
	}
	var app struct {
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&app); err != nil || app.Slug == "" {
		return "", fmt.Errorf("%w: no slug in the answer", ErrFailed)
	}
	return app.Slug, nil
}

// ParsePrivateKey reads the app's private key in PEM, as GitHub gives it.
func ParsePrivateKey(text string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, errors.New("the key is not in PEM")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if rsaKey, ok := key.(*rsa.PrivateKey); err == nil && ok {
		return rsaKey, nil
	}
	return nil, errors.New("the key is not an RSA private key")
}
