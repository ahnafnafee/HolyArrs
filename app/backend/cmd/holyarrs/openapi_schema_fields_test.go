package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// The schemas under components are written by hand, so a field added to a
// delete or file-rules struct is easy to leave out of openapi.json. Each
// JSON name these answers send must be a property of its schema.
func TestOpenAPISchemasListEveryField(t *testing.T) {
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(readSpec(t), &spec); err != nil {
		t.Fatal(err)
	}
	for name, typ := range map[string]reflect.Type{
		"FileRules":  reflect.TypeOf(importer.FileRules{}),
		"RemoveFile": reflect.TypeOf(library.RemoveFile{}),
		"RemovePlan": reflect.TypeOf(library.RemovePlan{}),
	} {
		props := spec.Components.Schemas[name].Properties
		if len(props) == 0 {
			t.Fatalf("schema %s is missing", name)
		}
		for i := 0; i < typ.NumField(); i++ {
			tag, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
			if tag == "" || tag == "-" {
				continue
			}
			if _, ok := props[tag]; !ok {
				t.Errorf("schema %s has no property %q", name, tag)
			}
		}
	}
}
