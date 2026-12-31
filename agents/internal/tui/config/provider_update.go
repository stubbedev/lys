package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

type (
	ProviderField string
)

const (
	ProviderFieldName         ProviderField = "name"
	ProviderFieldType         ProviderField = "type"
	ProviderFieldBaseURL      ProviderField = "base_url"
	ProviderFieldAPIKey       ProviderField = "api_key"
	ProviderFieldExtraHeaders ProviderField = "extra_headers"
	ProviderFieldAPIVersion   ProviderField = "api_version"
	ProviderFieldProject      ProviderField = "project"
	ProviderFieldLocation     ProviderField = "location"
	ProviderFieldRegion       ProviderField = "region"
	ProviderFieldProfile      ProviderField = "profile"
	ProviderFieldModels       ProviderField = "models"
	ProviderFieldDiscover     ProviderField = "discover_models"
)

var providerFields = []ProviderField{
	ProviderFieldName,
	ProviderFieldType,
	ProviderFieldBaseURL,
	ProviderFieldAPIKey,
	ProviderFieldExtraHeaders,
	ProviderFieldAPIVersion,
	ProviderFieldProject,
	ProviderFieldLocation,
	ProviderFieldRegion,
	ProviderFieldProfile,
	ProviderFieldModels,
	ProviderFieldDiscover,
}

type (
	ProviderUpdate struct {
		Set   map[ProviderField]any `json:"set,omitempty"`
		Unset []ProviderField       `json:"unset,omitempty"`
	}
)

func (u ProviderUpdate) Empty() bool {
	return len(u.Set) == 0 && len(u.Unset) == 0
}

func (u ProviderUpdate) Validate() error {
	for field := range u.Set {
		if !slices.Contains(providerFields, field) {
			return fmt.Errorf("provider field %q cannot be written", field)
		}
	}
	for _, field := range u.Unset {
		if !slices.Contains(providerFields, field) {
			return fmt.Errorf("provider field %q cannot be written", field)
		}
		if _, ok := u.Set[field]; ok {
			return fmt.Errorf("provider field %q is both set and unset", field)
		}
	}
	return nil
}

// ApplyTo is settings with what u sets and unsets.
func (u ProviderUpdate) ApplyTo(settings ProviderConfig) (ProviderConfig, error) {
	if err := u.Validate(); err != nil {
		return ProviderConfig{}, err
	}
	if settings.ID == "" {
		return ProviderConfig{}, errors.New("provider settings carry no provider ID")
	}
	raw, err := json.Marshal(settings) //nolint:gosec // stays in this process
	if err != nil {
		return ProviderConfig{}, err
	}
	fields := map[string]any{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return ProviderConfig{}, err
	}
	for field, value := range u.Set {
		fields[string(field)] = value
	}
	for _, field := range u.Unset {
		delete(fields, string(field))
	}
	if raw, err = json.Marshal(fields); err != nil {
		return ProviderConfig{}, err
	}
	var out ProviderConfig
	if err := json.Unmarshal(raw, &out); err != nil {
		return ProviderConfig{}, fmt.Errorf("provider %s: %w", settings.ID, err)
	}
	out.ID = settings.ID
	return out, nil
}
