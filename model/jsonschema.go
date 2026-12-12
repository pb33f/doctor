// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/low"
	"github.com/pb33f/libopenapi/index"
	"github.com/pb33f/libopenapi/jsonschema"
	wc "github.com/pb33f/libopenapi/what-changed/model"
)

// NewSchemaGraph builds a tree for a schema or a collection and connects its indexed references.
func NewSchemaGraph(doc *jsonschema.Document) (*SourceGraph, error) {
	return newSchemaGraph(doc, nil, schemaFormat{})
}

// NewSchemaComparisonGraphs builds both source trees with shared IDs for matched
// resources, including resources that changed their canonical URI.
func NewSchemaComparisonGraphs(left, right *jsonschema.Document) (*SourceGraph, *SourceGraph, error) {
	r, err := NewSchemaGraph(right)
	if err != nil {
		return nil, nil, err
	}
	matches := jsonschema.MatchResources(left, right)
	format := schemaFormat{inlinePaths: inlineSchemaPaths(left, right, matches, r), lists: make(map[string]*yaml.Node)}
	for _, n := range r.Nodes {
		if n.IsArray && unorderedOperands(n.Label) {
			format.lists[n.Id] = n.Value
		}
	}
	l, err := newSchemaGraph(left, matches, format)
	if err != nil {
		r.Release()
		return nil, nil, err
	}
	return l, r, nil
}

type schemaGraphResource struct {
	path              string
	unmatchedEmbedded bool
}

// SchemaResourceNodeID returns the graph ID of a named resource. The comparison
// root keeps the ID "root".
func SchemaResourceNodeID(id string) string {
	return "schema[" + strconv.Quote(id) + "]"
}

// When an inline schema acquires or drops its $id, both sides still describe
// the same occurrence. Use the modified graph ID at that slot in the old tree.
func inlineSchemaPaths(left, right *jsonschema.Document, matches map[*jsonschema.Resource]*jsonschema.Resource, graph *SourceGraph) map[string]string {
	if left == nil || len(matches) == len(left.Resources) && len(matches) == len(right.Resources) {
		return nil
	}
	unmatched := make(map[string]bool)
	for _, resource := range right.Resources {
		if resource.Pointer != "" {
			unmatched[SchemaResourceNodeID(resource.ID)] = true
		}
	}
	for _, resource := range matches {
		delete(unmatched, SchemaResourceNodeID(resource.ID))
	}
	oldNamed := slices.ContainsFunc(left.Resources, func(r *jsonschema.Resource) bool { return r.Pointer != "" && matches[r] == nil })
	if !oldNamed && len(unmatched) == 0 {
		return nil
	}
	paths := make(map[string]string)
	for _, n := range graph.Nodes {
		if oldNamed && n.Type == "schema" {
			paths[n.Id] = n.Id
		}
		if !unmatched[n.Id] {
			continue
		}
		parent := n.DrInstance.(v3.Foundational).GetParent().GetNode()
		path := parent.Id
		if path == "root" {
			path = "$"
		}
		if parent.IsArray {
			path += "[" + n.Label + "]"
		} else {
			path = jsonschema.PropertyPath(path, n.Label)
		}
		paths[path] = n.Id
	}
	return paths
}

func newSchemaGraph(doc *jsonschema.Document, matches map[*jsonschema.Resource]*jsonschema.Resource, format schemaFormat) (*SourceGraph, error) {
	if doc == nil {
		return nil, fmt.Errorf("JSON Schema document required")
	}
	format.doc = doc
	format.resources = make(map[*yaml.Node]schemaGraphResource, len(doc.Resources))
	d := newSourceGraph(&format)
	var files []*jsonschema.Resource
	for _, resource := range doc.Resources {
		id := resource.ID
		if matched := matches[resource]; matched != nil {
			id = matched.ID
		}
		path := "$"
		if resource != doc.Root {
			path = SchemaResourceNodeID(id)
		}
		format.resources[resource.Node] = schemaGraphResource{path: path, unmatchedEmbedded: resource.Pointer != "" && matches[resource] == nil}
		if resource.Pointer == "" && resource != doc.Root {
			files = append(files, resource)
		}
	}
	if r := doc.Root; r != nil {
		d.Root = d.walk(r.Node, r.Source.Index, nil, "$", r.Label(), "document")
	} else {
		n := v3.NewSyntheticNode("root", "", "Schemas", "document")
		n.ArrayIndex, n.SourcePointer = -1, "#"
		f := &v3.Foundation{Node: n, PathSegment: n.Label, InstanceType: n.Type}
		f.JSONPathOnce.Do(func() { f.JSONPath = "$" })
		n.DrInstance = f
		d.Root, d.Nodes = n, []*v3.Node{n}
	}
	d.Root.DocumentKind = "jsonschema"
	slices.SortFunc(files, func(a, b *jsonschema.Resource) int { return strings.Compare(a.ID, b.ID) })
	for _, resource := range files {
		d.walk(resource.Node, resource.Source.Index, d.Root, "$", resource.Label(), "schema")
	}
	for _, ref := range doc.References {
		from, to := d.visited[ref.From], d.visited[ref.To]
		if from == nil || to == nil {
			return nil, fmt.Errorf("cannot locate schema reference %q", ref.Value)
		}
		// A reference may target an immediate child. Its edge also needs to
		// remain distinct from the containment edge with the same endpoints.
		edge := d.connect(from, to, ref.Value)
		edge.Id = "ref:" + from.Id
		if ref.Keyword == "$dynamicRef" {
			edge.Id = "ref:$dynamicRef:" + from.Id
		}
		edge.Kind, edge.Keyword = v3.EdgeKindReference, ref.Keyword
	}
	d.visited = nil
	d.format = nil
	return d, nil
}

// schemaFormat qualifies graph IDs by resource while report paths restart at each one.
type schemaFormat struct {
	doc         *jsonschema.Document
	resources   map[*yaml.Node]schemaGraphResource
	inlinePaths map[string]string
	lists       map[string]*yaml.Node
	moved       map[*yaml.Node]string
}

func unorderedOperands(keyword string) bool {
	return keyword == "anyOf" || keyword == "oneOf" || keyword == "allOf"
}

// Match unordered operands the same way as jsonschema.Compare. Identical
// operands pair in source order, then the remaining edits pair by position.
// Only graph IDs move. The original pointer and report path stay authored.
func (f *schemaFormat) pairOperands(path string, left, right []*yaml.Node) {
	if len(left) == 1 && len(right) == 1 {
		return
	}
	byHash := make(map[string][]int, len(right))
	for i, n := range right {
		h := low.HashYAMLNodeSlice([]*yaml.Node{n})
		byHash[h] = append(byHash[h], i)
	}
	taken := make([]bool, len(right))
	positions := make([]int, len(left))
	for i, n := range left {
		h := low.HashYAMLNodeSlice([]*yaml.Node{n})
		if queue := byHash[h]; len(queue) > 0 {
			positions[i], taken[queue[0]] = queue[0], true
			byHash[h] = queue[1:]
		} else {
			positions[i] = -1
		}
	}
	next := 0
	for i, j := range positions {
		if j < 0 {
			for next < len(right) && taken[next] {
				next++
			}
			if next < len(right) {
				j = next
				next++
			}
		}
		// A removed inline tail slot cannot be occupied on the modified side.
		_, named := f.resources[left[i]]
		if i == j || (j < 0 && i >= len(right) && !named) {
			continue
		}
		if f.moved == nil {
			f.moved = make(map[*yaml.Node]string)
		}
		if j < 0 {
			f.moved[left[i]] = "removed:" + path + "[" + strconv.Itoa(i) + "]"
		} else {
			f.moved[left[i]] = path + "[" + strconv.Itoa(j) + "]"
		}
	}
}

func (f *schemaFormat) place(value *yaml.Node, parent *v3.Node, path string) (string, string) {
	// Only the old list membership needs a separate ID. Its children still
	// belong to the resource, so nested lists must pair against its new tree.
	occurrence, local := strings.TrimPrefix(path, removedMembership), path
	resource, declared := f.resources[value]
	if declared {
		path, local = resource.path, "$"
	} else if parent != nil && parent.Id != "root" {
		// Report paths restart at every resource. Graph IDs carry the
		// resource prefix to distinguish equal paths across files.
		local = parent.DrInstance.(*v3.Foundation).JSONPath + path[len(parent.Id):]
		path = occurrence
	}
	// A named resource can survive elsewhere after leaving a list. Its old
	// membership must not share the surviving definition's graph ID.
	if moved := f.moved[value]; moved != "" {
		occurrence = moved
		if !declared {
			path = moved
		} else if strings.HasPrefix(moved, "removed:") {
			path = removedMembership + resource.path
		}
	} else if declared && f.lists != nil && parent != nil && parent.IsArray && unorderedOperands(parent.Label) && f.lists[parent.Id] == nil {
		path = removedMembership + resource.path
	}
	if !declared || resource.unmatchedEmbedded {
		if paired := f.inlinePaths[occurrence]; paired != "" {
			path = paired
		}
	}
	if value.Kind == yaml.SequenceNode && parent != nil && f.lists[path] != nil && f.doc.IsSchema(parent.Value) {
		f.pairOperands(path, value.Content, f.lists[path].Content)
	}
	return path, local
}

func (f *schemaFormat) setSourcePointer(n, parent *v3.Node, idx *index.SpecIndex, label string) {
	n.SourcePointer = "#"
	if parent != nil && parent.Origin != nil && parent.Origin.Index == idx {
		n.SourcePointer = parent.SourcePointer + "/" + strings.ReplaceAll(strings.ReplaceAll(label, "~", "~0"), "/", "~1")
	}
}

func (f *schemaFormat) childPath(path, key string) string { return jsonschema.PropertyPath(path, key) }

func (f *schemaFormat) childType(_, _, key string, child *yaml.Node) string {
	if f.doc.IsSchema(child) {
		return "schema"
	}
	return key
}

func (f *schemaFormat) isSchema(value *yaml.Node) bool { return f.doc.IsSchema(value) }

func (f *schemaFormat) collectsReferences() bool { return false }

const removedMembership = "removed-membership:"

// SchemaChangeTargetID returns the matching graph ID for an original-side edit.
// The enclosing schema owns the membership removal. Edits within a surviving
// resource follow that resource, even when it moved to a different source file.
func SchemaChangeTargetID(n *v3.Node, change *wc.Change) string {
	if id, ok := strings.CutPrefix(n.Id, removedMembership); ok && id == SchemaResourceNodeID(change.SchemaResource) {
		return id
	}
	return n.Id
}

// SchemaChangeNode locates an edit in its authored side and source.
func (d *SourceGraph) SchemaChangeNode(change *wc.Change, modified bool) *v3.Node {
	if change == nil {
		return nil
	}
	ctx := change.Context
	if ctx == nil {
		return nil
	}
	source, line, column := ctx.OriginalDocument, ctx.OriginalLine, ctx.OriginalColumn
	if modified {
		source, line, column = ctx.ModifiedDocument, ctx.NewLine, ctx.NewColumn
	}
	if line == nil || column == nil {
		return nil
	}
	return d.locations[sourcePosition{source, *line, *column}].node
}
