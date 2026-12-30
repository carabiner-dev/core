// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

// Package bindings defines the objects the platform binds into a language
// it embeds: an expression in a manifest's value
// (cloudbuilder-${repository.name}@...), a script, whatever comes next.
// One set of objects, under one set of names, for every component that
// lets a user refer to what the platform knows.
//
// The package is the catalog and the values, not a language: it says which
// objects and fields exist, what each is and who controls it, and it turns
// the objects a component holds into the variables an engine is given. A
// component chooses the objects it binds (a Scope: those one kind of
// manifest gets) and fills them; it never writes a name by hand.
//
// The objects are a view made to be referred to, not core's messages: the
// wire may change without the names a user wrote changing.
package bindings

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// The names of the objects, as an expression or a script writes them.
const (
	ObjectOrganization = "organization"
	ObjectProject      = "project"
	ObjectRepository   = "repository"
	ObjectRevision     = "revision"
	ObjectBranch       = "branch"
	ObjectTag          = "tag"
	ObjectRelease      = "release"
	ObjectArtifact     = "artifact"
)

// Organization is the tenant a manifest belongs to.
type Organization struct {
	Handle string `binding:"handle"`
}

// Project is the project a manifest belongs to.
type Project struct {
	Handle string `binding:"handle"`
}

// Repository is the repository a manifest is being resolved for.
type Repository struct {
	ID        string            `binding:"id"`
	Name      string            `binding:"name"`
	Namespace string            `binding:"namespace"`
	System    string            `binding:"system"`
	Host      string            `binding:"host"`
	URL       string            `binding:"url"`
	Labels    map[string]string `binding:"labels"`
}

// Revision is a commit of the repository.
type Revision struct {
	SHA   string `binding:"sha"`
	Short string `binding:"short"`
}

// Branch is a branch of the repository.
type Branch struct {
	Name string `binding:"name"`
}

// Tag is a tag of the repository.
type Tag struct {
	Name string `binding:"name"`
}

// Release is a release of the repository.
type Release struct {
	Name    string `binding:"name"`
	TagName string `binding:"tag_name"`
}

// Artifact is an artifact the repository published.
type Artifact struct {
	Name   string `binding:"name"`
	PURL   string `binding:"purl"`
	Kind   string `binding:"kind"`
	Digest string `binding:"digest"`
}

// Values are the objects a component holds when it resolves a manifest's
// values. One it does not hold is nil.
type Values struct {
	Organization *Organization
	Project      *Project
	Repository   *Repository
	Revision     *Revision
	Branch       *Branch
	Tag          *Tag
	Release      *Release
	Artifact     *Artifact
}

// FieldType is what a field holds.
type FieldType string

const (
	// TypeString is a string.
	TypeString FieldType = "string"
	// TypeStringMap is strings by name: labels.
	TypeStringMap FieldType = "map<string,string>"
)

// Control says who can change what a field holds, which a manifest's
// author weighs before deriving from it a value others rely on.
type Control string

const (
	// ControlPlatform is a value the platform makes and never changes: an
	// identity, an immutable handle.
	ControlPlatform Control = "platform"
	// ControlSource is a value set where the code lives: whoever may
	// rename a repository or push a tag at the forge changes it.
	ControlSource Control = "source"
	// ControlEditors is a value set on the platform by those who may edit
	// the object there: a repository's labels.
	ControlEditors Control = "editors"
)

// Field is one field of an object.
type Field struct {
	Name        string
	Type        FieldType
	Control     Control
	Description string
}

// Object is one object of the catalog.
type Object struct {
	Name        string
	Description string
	Fields      []Field
}

func str(name string, control Control, description string) Field {
	return Field{Name: name, Type: TypeString, Control: control, Description: description}
}

var catalog = []Object{
	{ObjectOrganization, "The organization the manifest belongs to.", []Field{
		str("handle", ControlPlatform, "Its handle, which never changes."),
	}},
	{ObjectProject, "The project the manifest belongs to.", []Field{
		str("handle", ControlPlatform, "Its handle, unique in the organization, which never changes."),
	}},
	{ObjectRepository, "The repository the manifest is being resolved for.", []Field{
		str("id", ControlPlatform, "The platform's identity of the repository, which survives a rename."),
		str("name", ControlSource, "Its name at the source, without the namespace: widgets."),
		str("namespace", ControlSource, "The namespace it lives under: the account at the source, a GitHub organization or user."),
		str("system", ControlPlatform, "The source system as the organization registered it: github."),
		str("host", ControlSource, "The host of the source: github.com."),
		str("url", ControlSource, "Its web address."),
		{Name: "labels", Type: TypeStringMap, Control: ControlEditors, Description: "Its labels on the platform, its own and the ones it inherits, by key."},
	}},
	{ObjectRevision, "The commit the manifest is being resolved at.", []Field{
		str("sha", ControlSource, "The commit's whole hash."),
		str("short", ControlSource, "Its first seven characters."),
	}},
	{ObjectBranch, "The branch the manifest is being resolved on.", []Field{
		str("name", ControlSource, "Its name, without refs/heads/."),
	}},
	{ObjectTag, "The tag the manifest is being resolved for.", []Field{
		str("name", ControlSource, "Its name, without refs/tags/."),
	}},
	{ObjectRelease, "The release the manifest is being resolved for.", []Field{
		str("name", ControlSource, "Its name."),
		str("tag_name", ControlSource, "The name of the tag it was cut from."),
	}},
	{ObjectArtifact, "The artifact the manifest is being resolved for.", []Field{
		str("name", ControlSource, "Its name, as it was published."),
		str("purl", ControlSource, "Its package URL."),
		str("kind", ControlPlatform, "What it is, as the platform tells it: container-image, binary, sbom."),
		str("digest", ControlSource, "Its digest, algorithm and value: sha256:..."),
	}},
}

// Objects returns the catalog: every object the platform binds, with its
// fields, in the order they are documented.
func Objects() []Object {
	out := make([]Object, len(catalog))
	for i, o := range catalog {
		out[i] = Object{Name: o.Name, Description: o.Description, Fields: slices.Clone(o.Fields)}
	}
	return out
}

// Lookup returns the object of a name.
func Lookup(name string) (Object, bool) {
	for _, o := range Objects() {
		if o.Name == name {
			return o, true
		}
	}
	return Object{}, false
}

// ErrUnknownObject is returned for a name that is no object of the catalog.
var ErrUnknownObject = errors.New("unknown object")

// ErrMissingObject is returned when the objects a component holds lack one
// its scope promises.
var ErrMissingObject = errors.New("object not given")

// Scope is the objects one kind of manifest gets: what its author may
// refer to, and what the component resolving it fills.
type Scope struct {
	names []string
}

// NewScope returns the scope of the objects named, in the catalog's order.
func NewScope(objects ...string) (Scope, error) {
	var names []string
	for _, o := range Objects() {
		if slices.Contains(objects, o.Name) {
			names = append(names, o.Name)
		}
	}
	for _, name := range objects {
		if !slices.Contains(names, name) {
			return Scope{}, fmt.Errorf("%w: %q (the objects are %s)", ErrUnknownObject, name, strings.Join(objectNames(), ", "))
		}
	}
	return Scope{names: names}, nil
}

// MustScope is NewScope for a scope written in code, where a wrong name is
// a bug.
func MustScope(objects ...string) Scope {
	s, err := NewScope(objects...)
	if err != nil {
		panic(err)
	}
	return s
}

// Names returns the names of the scope's objects.
func (s Scope) Names() []string { return slices.Clone(s.names) }

// Has says whether the scope has an object.
func (s Scope) Has(object string) bool { return slices.Contains(s.names, object) }

// Objects returns the scope's part of the catalog: what a manifest of
// this kind may refer to.
func (s Scope) Objects() []Object {
	out := make([]Object, 0, len(s.names))
	for _, o := range Objects() {
		if s.Has(o.Name) {
			out = append(out, o)
		}
	}
	return out
}

// Variables returns what an engine is given to resolve a manifest of this
// scope: each of the scope's objects by name, its fields by name. Objects
// outside the scope are left out even when given, so a manifest never
// reads what its kind was not promised; one of the scope that was not
// given is an error, so an expression never resolves against nothing.
func (s Scope) Variables(v *Values) (map[string]any, error) {
	if v == nil {
		v = &Values{}
	}
	given := v.objects()
	out := make(map[string]any, len(s.names))
	for _, name := range s.names {
		object, ok := given[name]
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrMissingObject, name)
		}
		out[name] = object
	}
	return out, nil
}

// objects returns the objects given, each as its fields by name.
func (v *Values) objects() map[string]map[string]any {
	out := map[string]map[string]any{}
	rv := reflect.ValueOf(v).Elem()
	for i := range rv.NumField() {
		ptr := rv.Field(i)
		if ptr.IsNil() {
			continue
		}
		out[strings.ToLower(rv.Type().Field(i).Name)] = fieldsOf(ptr.Elem())
	}
	return out
}

// fieldsOf returns an object's fields by the names of the catalog. A map
// that is nil reads as an empty one: a repository with no labels has
// labels, none of them.
func fieldsOf(object reflect.Value) map[string]any {
	out := make(map[string]any, object.NumField())
	for i := range object.NumField() {
		name := object.Type().Field(i).Tag.Get("binding")
		switch f := object.Field(i); f.Kind() { //nolint:exhaustive // the objects hold strings and maps of them
		case reflect.Map:
			labels := make(map[string]string, f.Len())
			for _, k := range f.MapKeys() {
				labels[k.String()] = f.MapIndex(k).String()
			}
			out[name] = labels
		default:
			out[name] = f.String()
		}
	}
	return out
}

func objectNames() []string {
	names := make([]string, 0, len(catalog))
	for _, o := range catalog {
		names = append(names, o.Name)
	}
	return names
}
