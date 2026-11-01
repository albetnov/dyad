package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pelletier/go-toml/v2"
	"github.com/tailscale/hujson"
)

// jsonPresent reports whether path holds a container entry named dyad.
func jsonPresent(s *Service, path, container string) (bool, error) {
	data, err := s.opts.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return false, nil
	}

	root, err := decodeJSONObject(data)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", path, err)
	}
	section, ok := root[container].(map[string]any)
	if !ok {
		return false, nil
	}
	_, ok = section[dyadKey]
	return ok, nil
}

// jsonMerge writes entry as path[container][dyad]. A new or empty file is
// written as a formatted document, optionally carrying schema. An existing
// document is patched in place so comments, whitespace, and unrelated members
// survive untouched.
func jsonMerge(s *Service, path, container string, entry map[string]any, schema string) error {
	data, err := s.opts.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		data = nil
	case err != nil:
		return fmt.Errorf("read %s: %w", path, err)
	}

	if len(bytes.TrimSpace(data)) == 0 {
		document := map[string]any{container: map[string]any{dyadKey: entry}}
		if schema != "" {
			document["$schema"] = schema
		}
		encoded, err := json.MarshalIndent(document, "", "  ")
		if err != nil {
			return fmt.Errorf("encode %s: %w", path, err)
		}
		if err := s.opts.WriteFile(path, append(encoded, '\n')); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		return nil
	}

	value, err := hujson.Parse(data)
	if err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}

	// A root that is not an object cannot hold the container; the patch below
	// reports that, which keeps the failure path identical to a missing parent.
	operations := make([]map[string]any, 0, 2)
	root, decodeErr := decodeJSONObject(data)
	if _, ok := root[container]; decodeErr != nil || !ok {
		operations = append(operations, map[string]any{
			"op":    "add",
			"path":  "/" + container,
			"value": map[string]any{},
		})
	}
	operations = append(operations, map[string]any{
		"op":    "add",
		"path":  "/" + container + "/" + dyadKey,
		"value": entry,
	})

	patch, err := json.Marshal(operations)
	if err != nil {
		return fmt.Errorf("encode patch for %s: %w", path, err)
	}
	if err := value.Patch(patch); err != nil {
		return fmt.Errorf("patch %s: %w", path, err)
	}
	if err := s.opts.WriteFile(path, value.Pack()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// decodeJSONObject decodes JSON with comments into a generic object. Standardize
// rewrites comment bytes with spaces in place, and a parsed AST aliases the same
// buffer, so the input is cloned first to keep comments intact for callers that
// patch the original bytes.
func decodeJSONObject(data []byte) (map[string]any, error) {
	standardized, err := hujson.Standardize(bytes.Clone(data))
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(standardized, &root); err != nil {
		return nil, err
	}
	return root, nil
}

// tomlPresent reports whether path holds a container entry named dyad.
func tomlPresent(s *Service, path, container string) (bool, error) {
	data, err := s.opts.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return false, nil
	}

	var root map[string]any
	if err := toml.Unmarshal(data, &root); err != nil {
		return false, fmt.Errorf("parse %s: %w", path, err)
	}
	section, ok := root[container].(map[string]any)
	if !ok {
		return false, nil
	}
	_, ok = section[dyadKey]
	return ok, nil
}

// tomlMerge appends the container table for entry. Existing bytes are never
// rewritten, so other tables and comments survive.
func tomlMerge(s *Service, path, container string, entry map[string]any) error {
	present, err := tomlPresent(s, path, container)
	if err != nil {
		return err
	}
	if present {
		return nil
	}

	data, err := s.opts.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		data = nil
	case err != nil:
		return fmt.Errorf("read %s: %w", path, err)
	}

	var encoded bytes.Buffer
	encoder := toml.NewEncoder(&encoded)
	document := map[string]any{container: map[string]any{dyadKey: entry}}
	if err := encoder.Encode(document); err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}

	out := data
	if len(bytes.TrimSpace(out)) > 0 {
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		out = append(out, '\n')
	}
	out = append(out, encoded.Bytes()...)

	if err := s.opts.WriteFile(path, out); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
