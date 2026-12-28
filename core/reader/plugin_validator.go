package reader

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/plugins/noctua/schema"
)

const manifestLimit = 64 << 10

var manifestSchema = sync.OnceValues(func() (*jsonschema.Resolved, error) {
	var spec jsonschema.Schema
	if err := json.Unmarshal([]byte(schema.Manifest()), &spec); err != nil {
		return nil, err
	}
	return spec.Resolve(nil)
})

// ValidatePluginManifest checks the wire representation, including duplicate
// keys, unknown fields and capability-specific grants, before decoding it.
func ValidatePluginManifest(data []byte) (model.PluginManifest, error) {
	var m model.PluginManifest
	if len(data) > manifestLimit {
		return m, errors.New("plugin.json exceeds 64 KiB")
	}
	var value any
	if err := jsonv2.Unmarshal(data, &value); err != nil {
		return m, fmt.Errorf("plugin.json: %w", err)
	}
	spec, err := manifestSchema()
	if err != nil {
		return m, fmt.Errorf("plugin schema: %w", err)
	}
	if err = spec.Validate(value); err != nil {
		return m, fmt.Errorf("plugin.json: %w", err)
	}
	if err = jsonv2.Unmarshal(data, &m); err != nil {
		return model.PluginManifest{}, err
	}
	return m, nil
}

// LoadPluginManifest reads plugin.json and checks the entrypoint within its
// directory. An optional digest covers the exact bytes of that file.
func LoadPluginManifest(path string) (model.PluginManifest, error) {
	var empty model.PluginManifest
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return empty, err
	}
	defer root.Close()
	f, err := root.Open(filepath.Base(path))
	if err != nil {
		return empty, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, manifestLimit+1))
	if err != nil {
		return empty, err
	}
	m, err := ValidatePluginManifest(data)
	if err != nil {
		return empty, err
	}
	if m.UI != "" {
		dir, err := root.OpenRoot("ui")
		if err != nil {
			return empty, fmt.Errorf("plugin UI root: %w", err)
		}
		defer dir.Close()
		ui, err := dir.Stat(filepath.FromSlash(strings.TrimPrefix(m.UI, "ui/")))
		if err != nil {
			return empty, fmt.Errorf("plugin UI: %w", err)
		}
		if !ui.Mode().IsRegular() {
			return empty, errors.New("plugin UI must be a regular file")
		}
	}
	entry, err := root.Open(filepath.FromSlash(m.Entrypoint))
	if err != nil {
		return empty, fmt.Errorf("open plugin entrypoint: %w", err)
	}
	defer entry.Close()
	stat, err := entry.Stat()
	if err != nil {
		return empty, err
	}
	if !stat.Mode().IsRegular() || stat.Size() == 0 {
		return empty, errors.New("plugin entrypoint must be a nonempty regular file")
	}
	if m.SHA256 != "" {
		h := sha256.New()
		if _, err = io.Copy(h, entry); err != nil {
			return empty, err
		}
		if !strings.EqualFold(m.SHA256, hex.EncodeToString(h.Sum(nil))) {
			return empty, errors.New("plugin entrypoint SHA-256 mismatch")
		}
	}
	return m, nil
}
