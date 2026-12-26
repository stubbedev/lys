package op

import (
	"encoding/json/jsontext"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/lib/jsontype"
)

// Schema is the JSON schema of the object Decode takes.
func (c *Call) Schema() map[string]any {
	properties := make(map[string]any, len(c.Params))
	required := []string{}
	for i := range c.Params {
		p := &c.Params[i]
		properties[p.Property()] = p.schema()
		if p.Required {
			required = append(required, p.Property())
		}
	}
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             required,
		"additionalProperties": false,
	}
}

func (p *Param) schema() map[string]any {
	value := map[string]any{"type": string(p.Type)}
	if p.Values != nil {
		value["enum"] = p.Values
	}
	if p.Secret {
		value["writeOnly"] = true
	}
	if p.Repeats {
		value = map[string]any{"type": "array", "items": value}
	}
	value["description"] = p.Help.In(locale.English())
	switch {
	case p.Default == "":
	case p.Type == jsontype.String:
		value["default"] = p.Default
	default:
		value["default"] = jsontext.Value(p.Default)
	}
	return value
}
