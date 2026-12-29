// Reading and writing settings.toml with legacy settings.json migration.
//
// Preferences are stored in plain text TOML. A legacy settings.json is
// migrated automatically on the first read: its values are preserved in
// settings.toml and the JSON file is renamed to settings.json.bak. Unknown
// keys (including server.* written by the Bun kit) are preserved on read
// and write.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// SettingType identifies the value type accepted by a known setting key.
type SettingType string

// Supported setting types.
const (
	SettingString  SettingType = "string"
	SettingNumber  SettingType = "number"
	SettingBoolean SettingType = "boolean"
	SettingEnum    SettingType = "enum"
)

// SettingDefinition describes a known key in settings.toml.
type SettingDefinition struct {
	Key         string      `json:"key"`
	Type        SettingType `json:"type"`
	Default     any         `json:"default"`
	Description string      `json:"description"`
	Values      []string    `json:"values,omitempty"`
}

// Settings holds nested configuration values.
type Settings map[string]any

// FlatEntry is a single dot-notation key/value pair from a flattened settings tree.
type FlatEntry struct {
	Key   string
	Value any
}

var settingsSchema = []SettingDefinition{
	{
		Key:         "output.format",
		Type:        SettingEnum,
		Default:     "text",
		Values:      []string{"text", "json"},
		Description: "Default CLI output format when --json is not given.",
	},
	{
		Key:         "output.colors",
		Type:        SettingBoolean,
		Default:     true,
		Description: "Use ANSI colors in text output. NO_COLOR=1 always disables them.",
	},
	{
		Key:         "tui.initialTab",
		Type:        SettingEnum,
		Default:     "overview",
		Values:      []string{"overview", "settings", "credentials", "docs", "about"},
		Description: "Tab opened when the TUI starts.",
	},
	{
		Key:         "tui.theme",
		Type:        SettingEnum,
		Default:     "terminal",
		Values:      []string{"terminal"},
		Description: "TUI colors always inherit the terminal palette.",
	},
	{
		Key:         "tui.icons",
		Type:        SettingEnum,
		Default:     "auto",
		Values:      []string{"auto", "nerd", "unicode", "ascii"},
		Description: "TUI icon set. `auto` (default) uses Nerd Font glyphs on Ghostty, Kitty, WezTerm and Omarchy, plain characters on the Linux console and Unicode symbols elsewhere.",
	},
	{
		Key:         "tui.motion",
		Type:        SettingBoolean,
		Default:     true,
		Description: "Short TUI animations (dialogs and toasts sliding in). Turn off for a static interface.",
	},
	{
		Key:         "tui.mouse",
		Type:        SettingBoolean,
		Default:     true,
		Description: "Mouse support in the TUI: click tabs, key bar items, help rows and list rows; wheel scrolls. Turn off to let the terminal select text.",
	},
	{
		Key:         "telemetry.enabled",
		Type:        SettingBoolean,
		Default:     false,
		Description: "Reserved for derived projects. The skeleton sends nothing.",
	},
}

// SettingsSchema returns a copy of all known settings definitions.
func SettingsSchema() []SettingDefinition {
	out := make([]SettingDefinition, len(settingsSchema))
	for i, def := range settingsSchema {
		cp := def
		if len(def.Values) > 0 {
			cp.Values = append([]string(nil), def.Values...)
		}
		out[i] = cp
	}
	return out
}

// DefaultSettings returns a nested Settings map populated with all defaults.
func DefaultSettings() Settings {
	result := Settings{}
	for _, def := range settingsSchema {
		SetPath(result, def.Key, def.Default)
	}
	return result
}

// ParseTOML decodes TOML text into a nested Settings map.
func ParseTOML(raw string) (Settings, error) {
	var data map[string]any
	if _, err := toml.Decode(raw, &data); err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string]any{}
	}
	return Settings(data), nil
}

// StringifyTOML encodes a nested Settings map as TOML text ending with a newline.
func StringifyTOML(settings Settings) (string, error) {
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	enc.Indent = ""
	if err := enc.Encode(map[string]any(settings)); err != nil {
		return "", err
	}
	text := buf.String()
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text, nil
}

func parseSettingsText(raw, path, format string) (Settings, error) {
	if format == "toml" {
		data, err := ParseTOML(raw)
		if err != nil {
			return nil, app.ErrConfig(fmt.Sprintf("%s does not contain valid TOML.", path), map[string]any{"path": path})
		}
		return data, nil
	}

	var decoded any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return nil, app.ErrConfig(fmt.Sprintf("%s does not contain valid JSON.", path), map[string]any{"path": path})
	}
	obj, ok := decoded.(map[string]any)
	if !ok {
		return nil, app.ErrConfig(fmt.Sprintf("%s must contain a JSON object.", path), map[string]any{"path": path})
	}
	return Settings(obj), nil
}

func readSettingsFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", app.ClassifyFSError(err, app.ExitConfig, fmt.Sprintf("Failed to read %s", path))
	}
	return string(data), nil
}

// MigrateLegacySettings migrates a legacy settings.json file to settings.toml
// and renames the JSON file to settings.json.bak. Returns nil if no migration
// was needed.
func MigrateLegacySettings() (Settings, error) {
	legacy := LegacySettingsPath()
	if Exists(SettingsPath()) || !Exists(legacy) {
		return nil, nil
	}
	raw, err := readSettingsFile(legacy)
	if err != nil {
		return nil, err
	}
	data, err := parseSettingsText(raw, legacy, "json")
	if err != nil {
		return nil, err
	}
	if _, err := WriteSettings(mergeSettings(DefaultSettings(), data)); err != nil {
		return nil, err
	}
	if err := os.Rename(legacy, legacy+".bak"); err != nil {
		return nil, app.ClassifyFSError(err, app.ExitConfig, fmt.Sprintf("Failed to rename %s", legacy))
	}
	return data, nil
}

// ReadSettings reads settings.toml, migrating a legacy settings.json if present.
// When settings.toml does not exist, returns the default settings.
func ReadSettings() (Settings, error) {
	if _, err := MigrateLegacySettings(); err != nil {
		return nil, err
	}
	path := SettingsPath()
	if !Exists(path) {
		return DefaultSettings(), nil
	}
	raw, err := readSettingsFile(path)
	if err != nil {
		return nil, err
	}
	parsed, err := parseSettingsText(raw, path, "toml")
	if err != nil {
		return nil, err
	}
	merged := mergeSettings(DefaultSettings(), parsed)
	SetPath(merged, "tui.theme", "terminal")
	return merged, nil
}

// WriteSettings writes settings.toml atomically with mode 0600.
func WriteSettings(settings Settings) (string, error) {
	if _, err := EnsureBaseDir(); err != nil {
		return "", err
	}
	path := SettingsPath()
	text, err := StringifyTOML(settings)
	if err != nil {
		return "", app.ErrConfig(err.Error(), map[string]any{"path": path})
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return "", app.ClassifyFSError(err, app.ExitConfig, fmt.Sprintf("Failed to write %s", path))
	}
	tmp := tmpFile.Name()
	if _, err := tmpFile.WriteString(text); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmp)
		return "", app.ClassifyFSError(err, app.ExitConfig, fmt.Sprintf("Failed to write %s", path))
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", app.ClassifyFSError(err, app.ExitConfig, fmt.Sprintf("Failed to write %s", path))
	}
	_ = os.Chmod(tmp, 0o600)
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", app.ClassifyFSError(err, app.ExitConfig, fmt.Sprintf("Failed to write %s", path))
	}
	return path, nil
}

// GetPath reads a value by dot notation. Reports whether the key exists.
func GetPath(object Settings, key string) (any, bool) {
	parts := strings.Split(key, ".")
	var current any = map[string]any(object)
	for _, part := range parts {
		m, ok := asMap(current)
		if !ok {
			return nil, false
		}
		val, exists := m[part]
		if !exists {
			return nil, false
		}
		current = val
	}
	return current, true
}

// SetPath sets a value by dot notation, creating intermediate tables as needed.
func SetPath(object Settings, key string, value any) {
	parts := strings.Split(key, ".")
	current := map[string]any(object)
	for _, part := range parts[:len(parts)-1] {
		next, ok := asMap(current[part])
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}

// RemovePath deletes a key by dot notation. Returns true if the key existed.
func RemovePath(object Settings, key string) bool {
	parts := strings.Split(key, ".")
	current := map[string]any(object)
	for _, part := range parts[:len(parts)-1] {
		next, ok := asMap(current[part])
		if !ok {
			return false
		}
		current = next
	}
	last := parts[len(parts)-1]
	if _, exists := current[last]; !exists {
		return false
	}
	delete(current, last)
	return true
}

// DefinitionOf looks up a key in the settings schema.
func DefinitionOf(key string) (SettingDefinition, bool) {
	for _, def := range settingsSchema {
		if def.Key == key {
			return def, true
		}
	}
	return SettingDefinition{}, false
}

// ConvertValue converts a CLI string value to the type declared by the schema.
// Keys outside the schema are accepted as plain strings.
func ConvertValue(key, text string) (any, error) {
	def, ok := DefinitionOf(key)
	if !ok {
		return text, nil
	}
	switch def.Type {
	case SettingBoolean:
		switch strings.ToLower(text) {
		case "true", "1", "yes", "on":
			return true, nil
		case "false", "0", "no", "off":
			return false, nil
		default:
			return nil, app.ErrConfig(fmt.Sprintf("%q expects true or false; got %q.", key, text), map[string]any{"key": key, "value": text})
		}
	case SettingNumber:
		num, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(num) || math.IsInf(num, 0) {
			return nil, app.ErrConfig(fmt.Sprintf("%q expects a number; got %q.", key, text), map[string]any{"key": key, "value": text})
		}
		if num == math.Trunc(num) && num >= math.MinInt64 && num <= math.MaxInt64 {
			return int64(num), nil
		}
		return num, nil
	case SettingEnum:
		for _, allowed := range def.Values {
			if allowed == text {
				return text, nil
			}
		}
		return nil, app.ErrConfig(
			fmt.Sprintf("%q accepts only: %s; got %q.", key, strings.Join(def.Values, ", "), text),
			map[string]any{"key": key, "value": text, "accepted": def.Values},
		)
	default:
		return text, nil
	}
}

// Flatten turns a nested Settings map into sorted dot.key entries.
func Flatten(object Settings) []FlatEntry {
	var entries []FlatEntry
	flattenInto(map[string]any(object), "", &entries)
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Key < entries[j].Key
	})
	return entries
}

func flattenInto(m map[string]any, prefix string, out *[]FlatEntry) {
	for k, v := range m {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		if sub, ok := asMap(v); ok {
			flattenInto(sub, full, out)
		} else {
			*out = append(*out, FlatEntry{Key: full, Value: v})
		}
	}
}

func mergeSettings(base, extra Settings) Settings {
	out := Settings{}
	for k, v := range base {
		out[k] = cloneValue(v)
	}
	for k, v := range extra {
		curMap, curIsMap := asMap(out[k])
		newMap, newIsMap := asMap(v)
		if curIsMap && newIsMap {
			out[k] = map[string]any(mergeSettings(Settings(curMap), Settings(newMap)))
		} else {
			out[k] = cloneValue(v)
		}
	}
	return out
}

func cloneValue(v any) any {
	if m, ok := asMap(v); ok {
		cp := make(map[string]any, len(m))
		for k, val := range m {
			cp[k] = cloneValue(val)
		}
		return cp
	}
	return v
}

func asMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case Settings:
		return map[string]any(m), true
	default:
		return nil, false
	}
}
