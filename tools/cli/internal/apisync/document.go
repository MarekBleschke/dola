package apisync

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// operation is one operation of the API, with everything a caller can send.
type operation struct {
	route  string   // method and path
	inputs []string // parameters and innermost body fields, sorted
}

type schema struct {
	Ref        string            `json:"$ref"`
	Properties map[string]schema `json:"properties"`
	Items      *schema           `json:"items"`
	ReadOnly   bool              `json:"readOnly"`

	// Ziva's inputs use none of these. A field behind one would go unnoticed, so
	// the check refuses them until it learns to read them.
	OneOf, AnyOf, AllOf  []json.RawMessage
	AdditionalProperties any
}

// readOperations reads the operations of an OpenAPI document by ID. It fails on
// anything that it would otherwise pass over.
func readOperations(document []byte) (map[string]operation, error) {
	var api struct {
		Paths map[string]map[string]struct {
			OperationID string
			Parameters  []struct{ Name string }
			RequestBody struct {
				Ref     string `json:"$ref"`
				Content map[string]struct{ Schema schema }
			}
		}
		Components struct{ Schemas map[string]schema }
	}
	if err := json.Unmarshal(document, &api); err != nil {
		return nil, err
	}
	operations := map[string]operation{}
	for path, methods := range api.Paths {
		for method, described := range methods {
			route, id := strings.ToUpper(method)+" "+path, described.OperationID
			if _, repeated := operations[id]; id == "" || repeated {
				return nil, fmt.Errorf("%s has no operationId of its own", route)
			}
			var inputs []string
			for _, parameter := range described.Parameters {
				if parameter.Name == "" {
					return nil, fmt.Errorf("%s has a parameter without a name", id)
				}
				inputs = append(inputs, parameter.Name)
			}
			if described.RequestBody.Ref != "" {
				return nil, fmt.Errorf("%s has a shared request body, which the sync check can't read yet", id)
			}
			for _, content := range described.RequestBody.Content {
				fields, err := innermostFields(content.Schema, "", api.Components.Schemas, nil)
				if err != nil {
					return nil, fmt.Errorf("the body of %s: %w", id, err)
				}
				inputs = append(inputs, fields...)
			}
			slices.Sort(inputs)
			operations[id] = operation{route: route, inputs: slices.Compact(inputs)}
		}
	}
	if len(operations) == 0 {
		return nil, errors.New("it has no operations")
	}
	return operations, nil
}

// innermostFields names the fields below a schema as cli.Use does: nested ones
// joined with dots, lists adding nothing. within holds the references that led here.
func innermostFields(at schema, name string, schemas map[string]schema, within []string) ([]string, error) {
	unreadable := func(what string) error {
		return fmt.Errorf("%q %s, which the sync check can't read yet", name, what)
	}
	if at.Ref != "" {
		target, exists := schemas[strings.TrimPrefix(at.Ref, "#/components/schemas/")]
		if !exists {
			return nil, unreadable("refers to the missing " + at.Ref)
		}
		if slices.Contains(within, at.Ref) {
			return nil, unreadable("contains itself")
		}
		return innermostFields(target, name, schemas, append(slices.Clone(within), at.Ref))
	}
	if len(at.OneOf)+len(at.AnyOf)+len(at.AllOf) > 0 {
		return nil, unreadable("combines schemas")
	}
	if at.AdditionalProperties != nil && at.AdditionalProperties != false {
		return nil, unreadable("takes any key")
	}
	if at.Items != nil {
		return innermostFields(*at.Items, name, schemas, within)
	}
	if len(at.Properties) == 0 {
		if name == "" {
			return nil, unreadable("has no named fields")
		}
		return []string{name}, nil
	}
	var fields []string
	for property, nested := range at.Properties {
		if nested.ReadOnly {
			continue
		}
		below, err := innermostFields(nested, strings.TrimPrefix(name+"."+property, "."), schemas, within)
		if err != nil {
			return nil, err
		}
		fields = append(fields, below...)
	}
	return fields, nil
}
