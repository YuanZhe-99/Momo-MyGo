package platform

import (
	"errors"
	"strings"

	"github.com/egoist/mygo"
)

// SecretServiceName is the OS credential store service name for Momo MyGo
// (macOS Keychain, Windows Credential Manager, Linux Secret Service, Android Keystore).
const SecretServiceName = "com.yuanzhe.momomygo"

// SecretStore stores small sensitive credentials (such as optional metadata
// provider API tokens or Jellyfin import tokens) in the operating system's
// native credential store rather than plaintext configuration files.
type SecretStore struct {
	service string
}

// NewSecretStore returns a SecretStore scoped to service (defaulting to
// SecretServiceName when empty).
func NewSecretStore(service string) SecretStore {
	service = strings.TrimSpace(service)
	if service == "" {
		service = SecretServiceName
	}
	return SecretStore{service: service}
}

// Service returns the OS credential store service identifier used by s.
func (s SecretStore) Service() string { return s.service }

// Set saves value under key in the OS credential store.
func (s SecretStore) Set(key string, value []byte) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("platform: empty secret key")
	}
	return mygo.Secrets.Service(s.service).Set(key, value)
}

// Get retrieves the secret stored under key from the OS credential store.
func (s SecretStore) Get(key string) ([]byte, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("platform: empty secret key")
	}
	return mygo.Secrets.Service(s.service).Get(key)
}

// Delete removes the secret stored under key from the OS credential store.
func (s SecretStore) Delete(key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("platform: empty secret key")
	}
	return mygo.Secrets.Service(s.service).Delete(key)
}
