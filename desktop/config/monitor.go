package config

import (
	"strings"

	"github.com/stubbedev/lys/lib/jsontype"
)

// PrimaryMonitor is the value that targets the primary output instead of a
// connector.
const PrimaryMonitor = "primary"

// monitorTarget is "primary" (the zero value) or a connector name; the
// OSD and the notification popups share it. "primary" matches
// case-insensitively and serializes back as "primary".
type monitorTarget struct {
	connector string
}

func onConnector(name string) monitorTarget {
	if strings.EqualFold(name, PrimaryMonitor) {
		return monitorTarget{}
	}
	return monitorTarget{connector: name}
}

// IsPrimary reports whether the surface follows the primary monitor.
func (m monitorTarget) IsPrimary() bool { return m.connector == "" }

// Connector is the configured connector name ("" for primary).
func (m monitorTarget) Connector() string { return m.connector }

// Matches reports whether the target selects the named output, given
// the name of the primary (first) output.
func (m monitorTarget) Matches(output, primary string) bool {
	if m.IsPrimary() {
		return output == primary
	}
	return output == m.connector
}

// UnmarshalConfig implements Unmarshaler.
func (m *monitorTarget) UnmarshalConfig(v any) error {
	s, ok := v.(string)
	if !ok {
		return invalidType(v, `"primary" or a connector name like "DP-1"`)
	}
	*m = onConnector(s)
	return nil
}

// MarshalConfig implements Marshaler.
func (m monitorTarget) MarshalConfig() any {
	if m.IsPrimary() {
		return PrimaryMonitor
	}
	return m.connector
}

func (monitorTarget) configSchema(*schemaGen) Schema {
	return Schema{
		Type:        jsontype.String,
		Description: `"primary" (lys-wm's primary_output, else the first output) or a monitor connector name (e.g. "DP-1")`,
		Default:     &SchemaDefault{PrimaryMonitor},
		Variants:    []string{PrimaryMonitor},
	}
}

func (monitorTarget) configVariants() []string { return []string{PrimaryMonitor} }

// OsdMonitor is the OSD's target monitor.
type OsdMonitor struct{ monitorTarget }

// OsdOnConnector targets one connector ("primary" stays the primary).
func OsdOnConnector(name string) OsdMonitor { return OsdMonitor{onConnector(name)} }

// PopupMonitor is the notification popups' target monitor.
type PopupMonitor struct{ monitorTarget }

// PopupOnConnector targets one connector ("primary" stays the primary).
func PopupOnConnector(name string) PopupMonitor { return PopupMonitor{onConnector(name)} }
