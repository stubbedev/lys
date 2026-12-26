// Package jsontype names the types of a JSON value as JSON Schema does.
package jsontype

// Name is what a JSON Schema's "type" holds.
type Name string

// The types of a JSON value.
const (
	Boolean Name = "boolean"
	Integer Name = "integer"
	Number  Name = "number"
	String  Name = "string"
	Array   Name = "array"
	Object  Name = "object"
	Null    Name = "null"
)
