package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"tailscale.com/ipn/store"
	"tailscale.com/tsnet"
)

type OAuthTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

type AuthKeyResponse struct {
	Key string `json:"key"`
}

func GetTailScaleServer(hostname, authKey string) (*tsnet.Server, error) {
	logFunc := func(format string, args ...any) {
		slog.Debug(fmt.Sprintf("TSNet: "+format, args...))
	}
	memStore, err := store.New(logFunc, "mem:")
	if err != nil {
		return nil, err
	}
	return &tsnet.Server{
		Hostname:  hostname,
		AuthKey:   authKey,
		Ephemeral: true,
		Store:     memStore,
		UserLogf: func(format string, args ...any) {
			slog.Info(fmt.Sprintf(format, args...))
		},
		Logf: logFunc,
	}, nil
}

func GetOAuthToken(clientID, clientSecret string) (string, error) {
	data := url.Values{}
	data.Set("client_id", clientID)
	data.Set("client_secret", clientSecret)

	req, err := http.NewRequest("POST", "https://api.tailscale.com/api/v2/oauth/token", strings.NewReader(data.Encode()))
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("making request: %w", err)
	}
	defer func(Body io.ReadCloser) {
		_ = Body.Close()
	}(resp.Body)

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("OAuth request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var tokenResp OAuthTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", fmt.Errorf("decoding response: %w", err)
	}

	return tokenResp.AccessToken, nil
}

func CreateEphemeralAuthKey(accessToken, tag string) (string, error) {
	if !strings.HasPrefix(tag, "tag:") {
		tag = "tag:" + tag
	}
	payload := map[string]interface{}{
		"capabilities": map[string]interface{}{
			"devices": map[string]interface{}{
				"create": map[string]interface{}{
					"reusable":      false,
					"ephemeral":     true,
					"preauthorized": true,
					"tags":          []string{tag},
				},
			},
		},
		"expirySeconds": 900,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshaling payload: %w", err)
	}

	req, err := http.NewRequest("POST", "https://api.tailscale.com/api/v2/tailnet/-/keys", strings.NewReader(string(jsonData)))
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("making request: %w", err)
	}
	defer func(Body io.ReadCloser) {
		_ = Body.Close()
	}(resp.Body)

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("auth key request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var keyResp AuthKeyResponse
	if err := json.NewDecoder(resp.Body).Decode(&keyResp); err != nil {
		return "", fmt.Errorf("decoding response: %w", err)
	}

	return keyResp.Key, nil
}

func GetAuthKey(clientID, clientSecret, tag string) (string, error) {
	accessToken, err := GetOAuthToken(clientID, clientSecret)
	if err != nil {
		return "", fmt.Errorf("getting OAuth token: %w", err)
	}

	authKey, err := CreateEphemeralAuthKey(accessToken, tag)
	if err != nil {
		return "", fmt.Errorf("creating auth key: %w", err)
	}

	return authKey, nil
}
