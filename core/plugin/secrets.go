package plugin

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

const (
	maxSecretKeys      = 64
	maxSecretValueSize = 32 << 10
	secretFileName     = ".secrets.enc"
	vaultKeyFileName   = ".vault.key"
)

var secretKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)

// secretVault stores per-plugin secrets encrypted with AES-256-GCM outside each
// plugin's /data sandbox mount. Each plugin derives its own subkey via HMAC-SHA256.
type secretVault struct {
	dir    string
	master []byte
	mu     sync.Mutex
}

func newSecretVault(pluginsDir string, masterKey []byte) (*secretVault, error) {
	key := append([]byte(nil), masterKey...)
	if len(key) == 0 {
		keyPath := filepath.Join(pluginsDir, vaultKeyFileName)
		existing, err := os.ReadFile(keyPath)
		switch {
		case err == nil && len(existing) == 32:
			key = existing
		case errors.Is(err, fs.ErrNotExist):
			key = make([]byte, 32)
			if _, err := rand.Read(key); err != nil {
				return nil, err
			}
			tmp, err := os.CreateTemp(pluginsDir, ".vault-key-*")
			if err != nil {
				return nil, err
			}
			tmpName := tmp.Name()
			if err := tmp.Chmod(0600); err != nil {
				tmp.Close()
				os.Remove(tmpName)
				return nil, err
			}
			_, werr := tmp.Write(key)
			if err := errors.Join(werr, tmp.Close()); err != nil {
				os.Remove(tmpName)
				return nil, err
			}
			if err := os.Rename(tmpName, keyPath); err != nil {
				os.Remove(tmpName)
				return nil, err
			}
		case err != nil:
			return nil, err
		default:
			return nil, errors.New("corrupt plugin vault key")
		}
	} else if len(key) != 32 {
		return nil, errors.New("plugin vault key must be 32 bytes")
	}
	return &secretVault{dir: pluginsDir, master: key}, nil
}

func (v *secretVault) deriveKey(pluginID string) []byte {
	mac := hmac.New(sha256.New, v.master)
	mac.Write([]byte("noctua-plugin-secrets-v1\x00"))
	mac.Write([]byte(pluginID))
	return mac.Sum(nil)
}

func (v *secretVault) secretPath(pluginID string) (string, error) {
	if !filepath.IsLocal(pluginID) || pluginID == "" {
		return "", fs.ErrInvalid
	}
	return filepath.Join(v.dir, pluginID, secretFileName), nil
}

func (v *secretVault) loadLocked(pluginID string) (map[string]string, error) {
	p, err := v.secretPath(pluginID)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(v.deriveKey(pluginID))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return nil, errors.New("corrupt plugin secret store")
	}
	plain, err := gcm.Open(nil, raw[:ns], raw[ns:], []byte(pluginID))
	if err != nil {
		return nil, errors.New("failed to decrypt plugin secrets")
	}
	out := map[string]string{}
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (v *secretVault) saveLocked(pluginID string, data map[string]string) error {
	p, err := v.secretPath(pluginID)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		err := os.Remove(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	plain, err := json.Marshal(data)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(v.deriveKey(pluginID))
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	ciphertext := gcm.Seal(nonce, nonce, plain, []byte(pluginID))

	dir := filepath.Dir(p)
	tmp, err := os.CreateTemp(dir, ".secrets-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	_, werr := tmp.Write(ciphertext)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, p); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func (v *secretVault) Get(pluginID, key string) (string, bool, error) {
	if !secretKeyPattern.MatchString(key) {
		return "", false, errors.New("invalid secret key")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	data, err := v.loadLocked(pluginID)
	if err != nil {
		return "", false, err
	}
	val, ok := data[key]
	return val, ok, nil
}

func (v *secretVault) Set(pluginID, key, value string) error {
	if !secretKeyPattern.MatchString(key) {
		return errors.New("invalid secret key")
	}
	if len(value) > maxSecretValueSize {
		return errors.New("secret value exceeds 32 KiB limit")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	data, err := v.loadLocked(pluginID)
	if err != nil {
		return err
	}
	if _, exists := data[key]; !exists && len(data) >= maxSecretKeys {
		return errors.New("plugin secret key limit exceeded")
	}
	data[key] = value
	return v.saveLocked(pluginID, data)
}

func (v *secretVault) Delete(pluginID, key string) error {
	if !secretKeyPattern.MatchString(key) {
		return errors.New("invalid secret key")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	data, err := v.loadLocked(pluginID)
	if err != nil {
		return err
	}
	delete(data, key)
	return v.saveLocked(pluginID, data)
}

func (v *secretVault) Clear(pluginID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.saveLocked(pluginID, nil)
}
