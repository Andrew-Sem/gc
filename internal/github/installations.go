package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
)

type installationRef struct {
	ID int64 `json:"id"`
}

func (c *Client) installations(ctx context.Context) ([]installationRef, error) {
	var found []installationRef
	if err := c.get(ctx, c.apiURL+"/app/installations?per_page=100", c.appToken(), &found); err != nil {
		return nil, err
	}
	return found, nil
}

// Installed says whether the app is installed on at least one account.
func (c *Client) Installed(ctx context.Context) (bool, error) {
	found, err := c.installations(ctx)
	return len(found) > 0, err
}

// InstalledRepositories lists the repositories that the app's installations reach, sorted.
func (c *Client) InstalledRepositories(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupLimit)
	defer cancel()
	found, err := c.installations(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, installation := range found {
		token, err := c.readToken(ctx, installation.ID)
		if err != nil {
			return nil, err
		}
		var page struct {
			Repositories []struct {
				FullName string `json:"full_name"`
			} `json:"repositories"`
		}
		if err := c.get(ctx, c.apiURL+"/installation/repositories?per_page=100", token, &page); err != nil {
			return nil, err
		}
		for _, repository := range page.Repositories {
			names = append(names, repository.FullName)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// readToken is a token of the installation that can only read metadata.
func (c *Client) readToken(ctx context.Context, installation int64) (string, error) {
	body, _ := json.Marshal(map[string]any{"permissions": map[string]string{"metadata": "read"}})
	resp, err := c.send(ctx, http.MethodPost, fmt.Sprintf("%s/app/installations/%d/access_tokens", c.apiURL, installation), c.appToken(), body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var token struct {
		Token string `json:"token"`
	}
	if resp.StatusCode != http.StatusCreated || json.NewDecoder(resp.Body).Decode(&token) != nil || token.Token == "" {
		return "", fmt.Errorf("%w: answered %d to a token request", ErrFailed, resp.StatusCode)
	}
	return token.Token, nil
}
