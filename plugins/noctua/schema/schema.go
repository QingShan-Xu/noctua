// Package schema provides Noctua's bundled JSON Schema to offline validators.
package schema

import _ "embed"

//go:embed plugin.schema.json
var manifest string

// Manifest returns the draft 2020-12 schema for plugin.json.
func Manifest() string { return manifest }
