// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package bindings

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The catalog is what is documented and the structs are what is filled:
// every object of one is an object of the other, field by field, so no
// name is documented that is never given and none given that is not
// documented.
func TestTheCatalogIsTheObjects(t *testing.T) {
	values := reflect.TypeOf(Values{})
	if values.NumField() != len(Objects()) {
		t.Fatalf("Values holds %d objects, the catalog %d", values.NumField(), len(Objects()))
	}
	for i, object := range Objects() {
		field := values.Field(i)
		if !strings.EqualFold(field.Name, object.Name) {
			t.Errorf("object %d: Values has %s, the catalog %s", i, field.Name, object.Name)
			continue
		}
		if object.Description == "" {
			t.Errorf("%s has no description", object.Name)
		}
		st := field.Type.Elem()
		var got []string
		for j := range st.NumField() {
			name := st.Field(j).Tag.Get("binding")
			if name == "" {
				t.Errorf("%s.%s has no binding name", object.Name, st.Field(j).Name)
			}
			got = append(got, name)
		}
		var want []string
		for j, f := range object.Fields {
			want = append(want, f.Name)
			if f.Description == "" || f.Control == "" {
				t.Errorf("%s.%s lacks its description or who controls it", object.Name, f.Name)
			}
			wantType := TypeString
			if j < st.NumField() && st.Field(j).Type.Kind() == reflect.Map {
				wantType = TypeStringMap
			}
			if f.Type != wantType {
				t.Errorf("%s.%s is documented as %s and held as %s", object.Name, f.Name, f.Type, wantType)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the struct has %v, the catalog %v", object.Name, got, want)
		}
	}
}

func TestAScopeGivesItsObjectsAndNoOther(t *testing.T) {
	scope, err := NewScope(ObjectArtifact, ObjectRepository, ObjectProject)
	if err != nil {
		t.Fatal(err)
	}
	// In the catalog's order, whatever order they were named in.
	if got := scope.Names(); !slices.Equal(got, []string{ObjectProject, ObjectRepository, ObjectArtifact}) {
		t.Errorf("names = %v", got)
	}
	if len(scope.Objects()) != 3 || scope.Has(ObjectTag) {
		t.Errorf("scope objects = %v", scope.Objects())
	}

	vars, err := scope.Variables(&Values{
		Organization: &Organization{Handle: "acme"}, // given, not in the scope
		Project:      &Project{Handle: "widgets"},
		Repository:   &Repository{Name: "panoptes", Namespace: "carabiner-dev", Labels: map[string]string{"builder": "cloudbuild"}},
		Artifact:     &Artifact{Kind: "container-image", Digest: "sha256:abc"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := vars[ObjectOrganization]; ok || len(vars) != 3 {
		t.Errorf("variables = %v, want the scope's three objects alone", vars)
	}
	repository, ok := vars[ObjectRepository].(map[string]any)
	if !ok {
		t.Fatalf("repository = %T", vars[ObjectRepository])
	}
	if repository["name"] != "panoptes" || repository["namespace"] != "carabiner-dev" || repository["url"] != "" {
		t.Errorf("repository = %v", repository)
	}
	if labels, ok := repository["labels"].(map[string]string); !ok || labels["builder"] != "cloudbuild" {
		t.Errorf("labels = %v", repository["labels"])
	}

	// No labels are labels, none of them: never a nil an engine trips on.
	vars, err = MustScope(ObjectRepository).Variables(&Values{Repository: &Repository{Name: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if labels, ok := vars[ObjectRepository].(map[string]any)["labels"].(map[string]string); !ok || labels == nil {
		t.Errorf("labels of a repository with none = %#v", vars[ObjectRepository])
	}
}

func TestAScopeRefusesWhatItCannotGive(t *testing.T) {
	if _, err := NewScope(ObjectRepository, "pipeline"); !errors.Is(err, ErrUnknownObject) || !strings.Contains(err.Error(), ObjectArtifact) {
		t.Errorf("an object that does not exist: %v, want it refused with the objects there are", err)
	}
	scope := MustScope(ObjectRepository, ObjectArtifact)
	if _, err := scope.Variables(&Values{Repository: &Repository{Name: "x"}}); !errors.Is(err, ErrMissingObject) {
		t.Errorf("an object of the scope not given: %v", err)
	}
	if _, err := scope.Variables(nil); !errors.Is(err, ErrMissingObject) {
		t.Errorf("no values at all: %v", err)
	}
}

func TestTheCatalogIsNotChangedByItsReaders(t *testing.T) {
	objects := Objects()
	objects[0].Fields[0].Name = "changed"
	if o, _ := Lookup(ObjectOrganization); o.Fields[0].Name != "handle" {
		t.Error("a reader changed the catalog")
	}
	if _, ok := Lookup("nothing"); ok {
		t.Error("found an object that does not exist")
	}
}
