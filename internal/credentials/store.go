// Package credentials owns access to Claude Code's native credential stores.
// It does not refresh tokens, copy credentials, or infer ownership from a hash.
package credentials

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
)

var (
	ErrNotFound            = errors.New("credentials not found")
	ErrOwnershipUnverified = errors.New("credential ownership cannot be verified")
)

type OAuth struct {
	AccessToken      string `json:"accessToken"`
	ExpiresAt        int64  `json:"expiresAt"`
	SubscriptionType string `json:"subscriptionType"`
	RateLimitTier    string `json:"rateLimitTier"`
}

// Store defines the read and removal precondition for one native store.
// Read distinguishes absence from access and format errors. CheckRemoval
// succeeds only when no external credential needs an unsafe deletion.
// Managed file credentials are removed by the profile's confined removal,
// not by an independent filesystem operation.
type Store interface {
	Read(context.Context, string) (OAuth, error)
	CheckRemoval(context.Context, string) error
}

// Native selects one store by operating system. There is no cross-store fallback.
func Native() (Store, error) {
	switch runtime.GOOS {
	case "linux":
		return fileStore{}, nil
	case "darwin":
		return keychainStore{run: runSecurity}, nil
	default:
		return nil, fmt.Errorf("unsupported credential store on %s", runtime.GOOS)
	}
}

func parse(data []byte) (OAuth, error) {
	var document struct {
		OAuth OAuth `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return OAuth{}, fmt.Errorf("invalid credentials JSON")
	}
	if document.OAuth.AccessToken == "" {
		return OAuth{}, fmt.Errorf("credentials contain no OAuth token")
	}
	return document.OAuth, nil
}
