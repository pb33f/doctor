// Copyright 2024 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0
// https://pb33f.io

package model

// Code may be used for internal and open source projects only and may not be distributed commercially.
// If you wish to use this code in a competitive or commercial product, please contact sales@pb33f.io

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	drV3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel/high"
	highbase "github.com/pb33f/libopenapi/datamodel/high/base"
	"github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/datamodel/low"
	"github.com/pb33f/libopenapi/index"
	"github.com/pb33f/libopenapi/orderedmap"
)

// DrDocument is a turbocharged version of the libopenapi Document model. The doctor
// provides a much more powerful way to navigate an OpenAPI document.
//
// DrDocument also absorbs results from vacuum rules, and allows them to be attached contextually
// to the models they represent.
//
// The doctor is the library we wanted all along. The doctor is the library we deserve.
type DrDocument struct {
	BuildErrors    []*drV3.BuildError
	Schemas        []*drV3.Schema
	SkippedSchemas []*drV3.Schema
	Parameters     []*drV3.Parameter
	Headers        []*drV3.Header
	MediaTypes     []*drV3.MediaType
	V3Document     *drV3.Document
	Nodes          []*drV3.Node
	Edges          []*drV3.Edge
	StorageRoot    string
	index          *index.SpecIndex
	lineObjects    map[int][]any
	lineObjectPtrs map[int]map[uintptr]struct{}
	linePaths      map[int]map[string]struct{}
	denseOwners    map[int]func() nodeOwners
	lineTwins      map[int][]any
	places         *linePlaces
}

// Release nils all fields that can pin YAML node trees, SpecIndex maps, or
// libopenapi documents in memory. This includes unexported fields (index,
// lineObjects) that callers outside this package cannot reach directly.
// Call this once all serialization work is done with the DrDocument.
func (d *DrDocument) Release() {
	if d == nil {
		return
	}
	d.index = nil
	d.lineObjects = nil
	d.lineObjectPtrs = nil
	d.linePaths = nil
	d.denseOwners = nil
	d.lineTwins = nil
	d.places = nil
	d.BuildErrors = nil
	d.Schemas = nil
	d.SkippedSchemas = nil
	d.Parameters = nil
	d.Headers = nil
	d.MediaTypes = nil
	d.V3Document = nil
	d.Nodes = nil
	d.Edges = nil
}

type DrConfig struct {
	BuildGraph         bool
	RenderChanges      bool
	UseSchemaCache     bool
	DeterministicPaths bool // When true, schemas always return their definition-site path
	SyncWalk           bool // When true, walk all branches synchronously for reproducible output
	WalkWorkers        int  // Optional bounded worker count; <= 0 uses the default
	// CompactCards sizes graph nodes for the compact card style once the graph
	// is built. See DrDocument.SizeCompactCards. When false, nodes keep the
	// sizes the classic cards have always been given.
	CompactCards bool
}

type walkOptions struct {
	SyncWalk    bool
	WalkWorkers int
}

func shouldRunCachedWalkSynchronously(config *DrConfig, options walkOptions) bool {
	// The schema cache needs a strict happens-before relationship: one schema
	// owner must finish building before repeated occurrences hydrate from it.
	// Worker-pool walking breaks that contract by allowing concurrent cache
	// misses to build and publish the same subtree more than once. Cached walks
	// therefore run synchronously; uncached walks can still use the pool.
	return config != nil && config.UseSchemaCache && !options.SyncWalk
}

type HasValue interface {
	GetValue() interface{}
}

type foundationalCollectionState struct {
	rootSource        *index.SpecIndex
	rootPositions     map[uint64]int
	externalPositions map[*index.SpecIndex]map[uint64]int
}

type foundationalCollectionStates struct {
	skippedSchemas foundationalCollectionState
	schemas        foundationalCollectionState
	parameters     foundationalCollectionState
	headers        foundationalCollectionState
	mediaTypes     foundationalCollectionState
}

func newFoundationalCollectionState(
	rootSource *index.SpecIndex,
	estimatedItems int,
) foundationalCollectionState {
	return foundationalCollectionState{
		rootSource:    rootSource,
		rootPositions: make(map[uint64]int, estimatedItems),
	}
}

// sourcePositions returns the position map for one source domain.
//
// A nil source needs no special case: it compares equal to a nil rootSource and is a legal map key
// otherwise, so it behaves as a domain like any other. In practice it does not arise, because every
// emit site reads the source off a built low level model.
func (s *foundationalCollectionState) sourcePositions(source *index.SpecIndex) map[uint64]int {
	if source == s.rootSource {
		return s.rootPositions
	}
	if s.externalPositions == nil {
		s.externalPositions = make(map[*index.SpecIndex]map[uint64]int)
	}
	positions := s.externalPositions[source]
	if positions == nil {
		positions = make(map[uint64]int)
		s.externalPositions[source] = positions
	}
	return positions
}

// collectFoundational deduplicates on (source, line, column) with canonical selection. The same
// object arrives more than once because concurrent walk paths reach it by different routes, and a
// line and column alone is not unique across a multi file document.
//
// An object with no node has no identity to deduplicate on, so it is kept, favouring a duplicate
// over dropping something real. Every emit site reads the node straight off a built low level
// model, so in practice this only guards a model with no yaml behind it at all.
func collectFoundational[T drV3.Foundational](
	items []T,
	state *foundationalCollectionState,
	item T,
	source *index.SpecIndex,
	node *yaml.Node,
) []T {
	if node == nil {
		return append(items, item)
	}

	positions := state.sourcePositions(source)
	position := uint64(node.Line)<<32 | uint64(node.Column)
	if existingIdx, exists := positions[position]; exists {
		if drV3.CompareByParentPosition(item, items[existingIdx]) {
			items[existingIdx] = item
		}
		return items
	}

	positions[position] = len(items)
	return append(items, item)
}

// NewDrDocument Create a new DrDocument from an OpenAPI v3+ document
func NewDrDocument(document *libopenapi.DocumentModel[v3.Document]) *DrDocument {
	if document == nil {
		return nil
	}
	doc := &DrDocument{
		index: document.Index,
	}
	doc.walkV3(&document.Model, false, true, false)
	return doc
}

// NewDrDocumentWithConfig Create a new DrDocument from an OpenAPI v3+ document and a configuration struct
func NewDrDocumentWithConfig(document *libopenapi.DocumentModel[v3.Document], config *DrConfig) *DrDocument {
	if document == nil {
		return nil
	}
	doc := &DrDocument{
		index: document.Index,
	}
	doc.walkV3WithConfig(&document.Model, config)
	return doc
}

// NewDrDocumentAndGraph Create a new DrDocument from an OpenAPI v3+ document, and create a graph of the model.
func NewDrDocumentAndGraph(document *libopenapi.DocumentModel[v3.Document]) *DrDocument {
	if document == nil {
		return nil
	}
	doc := &DrDocument{
		index: document.Index,
	}
	doc.walkV3(&document.Model, true, true, true)
	return doc
}

// LocateModelsByKeyAndValue finds the model represented by the line number of the supplied node. This method will
// locate every model that points to the supplied key and value node. There could be many models that point to the same
// key and value node, so this method will return a slice of models.
func (w *DrDocument) LocateModelsByKeyAndValue(key, value *yaml.Node) ([]drV3.Foundational, error) {
	if key == nil {
		return nil, fmt.Errorf("key is nil, cannot locate model")
	}
	if key.Line == 0 {
		return nil, fmt.Errorf("key line is 0, cannot locate model")
	}
	if w == nil {
		return nil, fmt.Errorf("DrDocument is nil, cannot locate model")
	}

	// compute the value hash at most once, and only for plausible matches.
	var valueHash string
	matchesRoot := func(root *yaml.Node) bool {
		if value == root {
			return true
		}
		if differentHashPrefix(value, root) {
			return false
		}
		if valueHash == "" {
			valueHash = index.HashNode(value)
		}
		return valueHash == index.HashNode(root)
	}

	// now we have an origin, we can locate that model.
	if len(w.objectsAt(key)) == 0 {
		return nil, fmt.Errorf("model not found at line %d", key.Line)
	}

	// A model built from these exact nodes is the answer. The origin search below matches on line, column and
	// content, so in a multi-file document it can pick another file that has an equal node at the same position,
	// and then return that file's models.
	if owners := w.modelsOwningNodes(key, value); len(owners) > 0 {
		return stableLocatedModels(owners), nil
	}

	// find the origin of the node
	origin := w.index.GetRolodex().FindNodeOriginWithValue(key, value, nil, "")
	if origin == nil {
		return nil, fmt.Errorf("origin not found for key node")
	}

	if origin.AbsoluteLocationValue != "" { // if the key and value have different origins (external refs)
		// extract objects from line
		objects := w.objectsAt(originNode(origin.ValueNode, origin.LineValue, origin.ColumnValue))
		if objects == nil {
			return nil, fmt.Errorf("model not found at line %d", origin.LineValue)
		}

		if len(objects) > 0 {
			var filteredObjects []drV3.Foundational
			for _, o := range objects {
				if hv, ok := o.(drV3.HasValue); ok {
					if gl, ll := hv.GetValue().(high.GoesLowUntyped); ll {
						if hi, kk := gl.GoLowUntyped().(drV3.HasIndex); kk {
							idx := hi.GetIndex()
							if idx != nil {
								if idx.GetSpecAbsolutePath() == origin.AbsoluteLocationValue {
									// check the parents match.
									if w.sameLine(parentKeyNode(o.(drV3.Foundational)), key) {
										filteredObjects = append(filteredObjects, o.(drV3.Foundational))
										continue
									}
								}
							}
						}

						if hrn, ko := gl.GoLowUntyped().(low.HasRootNode); ko {
							rn := hrn.GetRootNode()
							if rn != nil {
								// check root node from low value against parent node

								if w.sameLine(parentKeyNode(o.(drV3.Foundational)), key) {
									if matchesRoot(rn) {
										filteredObjects = append(filteredObjects, o.(drV3.Foundational))
										continue
									}
								}
							}
						}
					}
				}
			}
			if len(filteredObjects) > 0 {
				return stableLocatedModels(filteredObjects), nil
			}
		}
		return nil, fmt.Errorf("model not found at line %d", origin.LineValue)

	} else { // key and value are in the same origin

		objects := w.objectsAt(originNode(origin.Node, origin.Line, origin.Column))
		if objects == nil {
			return nil, fmt.Errorf("model not found at line %d", origin.Line)
		}
		var filteredObjects []drV3.Foundational

		if len(objects) > 0 {

			for _, o := range objects {
				if hv, ok := o.(drV3.HasValue); ok {
					if gl, ll := hv.GetValue().(high.GoesLowUntyped); ll {
						if hi, kk := gl.GoLowUntyped().(drV3.HasIndex); kk {
							idx := hi.GetIndex()
							if idx != nil {
								if idx.GetSpecAbsolutePath() == origin.AbsoluteLocation {
									filteredObjects = append(filteredObjects, o.(drV3.Foundational))
									continue
								}
							}
						}
						if hrn, ko := gl.GoLowUntyped().(low.HasRootNode); ko {
							rn := hrn.GetRootNode()
							if rn != nil {

								if matchesRoot(rn) {
									filteredObjects = append(filteredObjects, o.(drV3.Foundational))
									continue
								}
							}
						}
					}
				}
			}
			if len(filteredObjects) > 0 {
				return stableLocatedModels(filteredObjects), nil
			}
		}
	}
	return nil, fmt.Errorf("model not found at line %d", key.Line)
}

// originNode returns the node an origin was found at, or one that stands at its position.
func originNode(node *yaml.Node, line, column int) *yaml.Node {
	if node != nil && node.Line == line {
		return node
	}
	return &yaml.Node{Line: line, Column: column}
}

func parentKeyNode(model drV3.Foundational) *yaml.Node {
	parent := model.GetParent()
	if parent == nil {
		return nil
	}
	return parent.GetKeyNode()
}

// HashNode writes the tag, decimal line and column, then the value and
// children without separators. Reject only a mismatch within the common
// prefix. For example, (1, 23) and (12, 3) both contribute "123".
func differentHashPrefix(a, b *yaml.Node) bool {
	if a == nil || b == nil {
		return false
	}
	if a.Tag != b.Tag {
		n := min(len(a.Tag), len(b.Tag))
		return a.Tag[:n] != b.Tag[:n]
	}
	if a.Line == b.Line && a.Column == b.Column {
		return false
	}
	if a.Line < 0 || b.Line < 0 || a.Column < 0 || b.Column < 0 {
		return false
	}
	var left, right [40]byte
	x := strconv.AppendInt(left[:0], int64(a.Line), 10)
	x = strconv.AppendInt(x, int64(a.Column), 10)
	y := strconv.AppendInt(right[:0], int64(b.Line), 10)
	y = strconv.AppendInt(y, int64(b.Column), 10)
	n := min(len(x), len(y))
	return string(x[:n]) != string(y[:n])
}

// modelsOwningNodes starts with the models on the key and value lines, following cached parent
// properties for a lazy schema field. A model with these exact nodes comes first. If there is none, a
// model whose mapping holds key with value is the answer, such as the schema that holds a `type` field or an `allOf`
// list. Only pointers are compared, so the result never crosses files.
func (w *DrDocument) modelsOwningNodes(key, value *yaml.Node) []drV3.Foundational {
	buckets := [2][]any{w.objectsAt(key)}
	if value != nil && value != key && (value.Line != key.Line || w.isDense(key.Line)) {
		buckets[1] = w.objectsAt(value)
	}

	var sites, holders []drV3.Foundational
	childForRead := schemaFieldAccessor(key, value)
	for _, bucket := range buckets {
		for _, object := range bucket {
			model, ok := object.(drV3.Foundational)
			if !ok {
				continue
			}
			if model.GetKeyNode() == key && model.GetValueNode() == value {
				// Members of a list such as allOf carry the list's key and value nodes as their own, but they do not
				// own them.
				if !isListMember(model, value) && !slices.Contains(sites, model) {
					sites = append(sites, model)
				}
				continue
			}
			// The line index stops at a cached schema's direct children. A
			// matching holder can still have a lazy child at this exact site.
			if (len(sites) != 0 && childForRead == nil) || !mappingHasPair(lowRootNode(object), key, value) {
				continue
			}
			if schema, ok := object.(*drV3.Schema); ok && childForRead != nil {
				addChild := func(holder *drV3.Schema) {
					proxy := childForRead(holder)
					if proxy == nil || proxy.Schema == nil || proxy.Schema.GetKeyNode() != key || proxy.Schema.GetValueNode() != value {
						return
					}
					if !slices.Contains(sites, drV3.Foundational(proxy.Schema)) {
						sites = append(sites, proxy.Schema)
					}
				}
				addChild(schema)
				w.visitNestedAliases(schema, addChild)
			}
			if len(sites) == 0 && !slices.Contains(holders, model) {
				holders = append(holders, model)
			}
		}
	}
	if len(sites) > 0 {
		return sites
	}
	return holders
}

// visitNestedAliases follows the authored schema path through cached parents
// whose descendants were never added to the line index.
func (w *DrDocument) visitNestedAliases(s *drV3.Schema, visit func(*drV3.Schema)) {
	proxy, ok := s.GetParent().(*drV3.SchemaProxy)
	if !ok {
		return
	}
	// NodeParent skips the dynamic value wrapper used for items and additionalProperties.
	parent, ok := proxy.GetNodeParent().(*drV3.Schema)
	if !ok || parent.IsAlias() {
		return
	}
	if parent.Value == nil || parent.Value.GoLow() == nil || parent.Value.GoLow().RootNode == nil {
		return
	}
	descend := func(alias *drV3.Schema) {
		if child := matchingSchemaProxy(alias, proxy); child != nil && child.Schema != nil {
			visit(child.Schema)
		}
	}
	for _, object := range w.objectsAt(parent.Value.GoLow().RootNode) {
		alias, ok := object.(*drV3.Schema)
		if ok && alias != parent && alias.Value == parent.Value && alias.IsAlias() {
			descend(alias)
		}
	}
	w.visitNestedAliases(parent, descend)
}

// matchingSchemaProxy selects the same property, list slot or field in a cached occurrence.
func matchingSchemaProxy(alias *drV3.Schema, proxy *drV3.SchemaProxy) *drV3.SchemaProxy {
	var properties *orderedmap.Map[string, *drV3.SchemaProxy]
	var list []*drV3.SchemaProxy
	switch proxy.GetPathSegment() {
	case "properties":
		properties = alias.PropertiesForRead()
	case "patternProperties":
		properties = alias.PatternPropertiesForRead()
	case "dependentSchemas":
		properties = alias.DependentSchemasForRead()
	case "allOf":
		list = alias.AllOfForRead()
	case "anyOf":
		list = alias.AnyOfForRead()
	case "oneOf":
		list = alias.OneOfForRead()
	case "prefixItems":
		list = alias.PrefixItemsForRead()
	default:
		if field := schemaFieldAccessor(proxy.GetKeyNode(), proxy.GetValueNode()); field != nil {
			return field(alias)
		}
	}
	if properties != nil {
		return properties.GetOrZero(proxy.Key)
	}
	if i := proxy.GetIndexValue(); i != nil && *i >= 0 && *i < len(list) {
		return list[*i]
	}
	return nil
}

// schemaFieldAccessor selects a single child before scanning the line buckets.
// Only a holder of the exact node pair needs to materialize its children.
func schemaFieldAccessor(key, value *yaml.Node) func(*drV3.Schema) *drV3.SchemaProxy {
	if key == nil || value == nil || value.Kind != yaml.MappingNode {
		return nil
	}
	switch key.Value {
	case "items":
		return func(s *drV3.Schema) *drV3.SchemaProxy { return dynamicSchemaChild(s.ItemsForRead()) }
	case "additionalProperties":
		return func(s *drV3.Schema) *drV3.SchemaProxy { return dynamicSchemaChild(s.AdditionalPropertiesForRead()) }
	case "unevaluatedProperties":
		return func(s *drV3.Schema) *drV3.SchemaProxy { return dynamicSchemaChild(s.UnevaluatedPropertiesForRead()) }
	case "contains":
		return (*drV3.Schema).ContainsForRead
	case "not":
		return (*drV3.Schema).NotForRead
	case "if":
		return (*drV3.Schema).IfForRead
	case "then":
		return (*drV3.Schema).ThenForRead
	case "else":
		return (*drV3.Schema).ElseForRead
	case "propertyNames":
		return (*drV3.Schema).PropertyNamesForRead
	case "unevaluatedItems":
		return (*drV3.Schema).UnevaluatedItemsForRead
	}
	return nil
}

func dynamicSchemaChild(v *drV3.DynamicValue[*highbase.SchemaProxy, bool, *drV3.SchemaProxy, bool]) *drV3.SchemaProxy {
	if v == nil {
		return nil
	}
	return v.A
}

// isListMember reports whether model is an element of the list value, by the list index that model or its parent
// proxy carries. The slot is not compared with the model's root: an alias slot and a $ref slot both hold another
// node than the low model's root.
func isListMember(model drV3.Foundational, list *yaml.Node) bool {
	if list == nil || list.Kind != yaml.SequenceNode {
		return false
	}
	index := model.GetIndexValue()
	if index == nil {
		if parent := model.GetParent(); parent != nil {
			index = parent.GetIndexValue()
		}
	}
	return index != nil && *index >= 0 && *index < len(list.Content)
}

// lowRootNode returns the root node of the low-level model behind object, or nil.
func lowRootNode(object any) *yaml.Node {
	hv, ok := object.(drV3.HasValue)
	if !ok {
		return nil
	}
	gl, ok := hv.GetValue().(high.GoesLowUntyped)
	if !ok {
		return nil
	}
	hrn, ok := gl.GoLowUntyped().(low.HasRootNode)
	if !ok {
		return nil
	}
	return hrn.GetRootNode()
}

// mappingHasPair reports whether mapping holds key, with value as its value. Callers that know only the field key
// pass it as both key and value.
func mappingHasPair(mapping, key, value *yaml.Node) bool {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i] == key {
			slot := mapping.Content[i+1]
			return value == key || slot == value || (value != nil && slot != nil && slot.Kind == yaml.AliasNode && slot.Alias == value)
		}
	}
	return false
}

// Most lines have one or two models. Avoid allocating a path set for them.
const denseLineSize = 32

type nodeOwners map[*yaml.Node][]drV3.Foundational

// Discard the write-side path sets once the walk ends. A large line only
// needs an ownership index if a caller looks up a model by its source node.
func (w *DrDocument) finishLineIndex() {
	w.findDenseLines()
	if len(w.linePaths) == 0 {
		return
	}
	w.denseOwners = make(map[int]func() nodeOwners, len(w.linePaths))
	for line := range w.linePaths {
		objects := w.lineObjects[line]
		w.denseOwners[line] = sync.OnceValue(func() nodeOwners {
			owners := make(nodeOwners, len(objects))
			for _, obj := range objects {
				model, ok := obj.(drV3.Foundational)
				if !ok {
					continue
				}
				nodes := [3]*yaml.Node{model.GetKeyNode(), model.GetValueNode(), lowRootNode(model)}
				for i, n := range nodes {
					if n != nil && n.Line == line && !slices.Contains(nodes[:i], n) {
						owners[n] = append(owners[n], model)
					}
				}
			}
			return owners
		})
	}
	w.linePaths = nil
}

// ModelsForNode returns only the models that own this exact key, value or
// root. Unlike LocateModelByLine, it cannot cross files or sibling fields.
func (w *DrDocument) ModelsForNode(node *yaml.Node) []drV3.Foundational {
	if w == nil || node == nil || node.Line == 0 {
		return nil
	}
	if owners := w.denseOwners[node.Line]; owners != nil {
		return stableLocatedModels(slices.Clone(owners()[node]))
	}
	var matches []drV3.Foundational
	for _, object := range w.lineObjects[node.Line] {
		m, ok := object.(drV3.Foundational)
		if !ok {
			continue
		}
		if m.GetKeyNode() == node || m.GetValueNode() == node || lowRootNode(m) == node {
			matches = append(matches, m)
		}
	}
	return stableLocatedModels(matches)
}

// LocateModel finds the models on the line of the supplied node. When the line holds many, such as a contract written
// as JSON on one line, it finds the ones that would be on the node's line if every key and list item had its own.
func (w *DrDocument) LocateModel(node *yaml.Node) ([]drV3.Foundational, error) {
	if node == nil {
		return nil, fmt.Errorf("node is nil, cannot locate model")
	}
	if node.Line == 0 {
		return nil, fmt.Errorf("node line is 0, cannot locate model")
	}
	if w == nil {
		return nil, fmt.Errorf("DrDocument is nil, cannot locate model")
	}
	if r := w.objectsAt(node); len(r) > 0 {
		result := make([]drV3.Foundational, 0, len(r))
		for _, item := range r {
			if f, ok := item.(drV3.Foundational); ok {
				result = append(result, f)
			}
		}
		return stableLocatedModels(result), nil
	}
	return nil, fmt.Errorf("model not found at line %d", node.Line)
}

// LocateModelByLine finds the model represented by the line number of the supplied node.
func (w *DrDocument) LocateModelByLine(line int) ([]drV3.Foundational, error) {
	if line == 0 {
		return nil, fmt.Errorf("line is 0, cannot locate model")
	}
	if w == nil {
		return nil, fmt.Errorf("DrDocument is nil, cannot locate model")
	}
	if w.lineObjects[line] == nil {
		return nil, fmt.Errorf("model not found at line %d", line)
	}
	if len(w.lineObjects[line]) > 0 {
		r := w.lineObjects[line]
		result := make([]drV3.Foundational, 0, len(r))
		for _, item := range r {
			if f, ok := item.(drV3.Foundational); ok {
				result = append(result, f)
			}
		}
		return stableLocatedModels(result), nil
	}
	return nil, fmt.Errorf("model not found at line %d", line)
}

func stableLocatedModels(models []drV3.Foundational) []drV3.Foundational {
	if len(models) < 2 {
		return models
	}

	seen := make(map[string]struct{}, len(models))
	stable := make([]drV3.Foundational, 0, len(models))
	for _, model := range models {
		if model == nil {
			continue
		}
		path := model.GenerateJSONPath()
		if path != "" {
			if _, ok := seen[path]; ok {
				continue
			}
			seen[path] = struct{}{}
		}
		stable = append(stable, model)
	}

	type locatedModelSortEntry struct {
		model drV3.Foundational
		key   string
	}
	var scratch [16]locatedModelSortEntry
	var entries []locatedModelSortEntry
	if len(stable) <= len(scratch) {
		entries = scratch[:len(stable)]
	} else {
		entries = make([]locatedModelSortEntry, len(stable))
	}
	for i, model := range stable {
		entries[i] = locatedModelSortEntry{
			model: model,
			key:   locatedModelSortKey(model),
		}
	}

	slices.SortFunc(entries, func(a, b locatedModelSortEntry) int {
		return strings.Compare(a.key, b.key)
	})
	for i, entry := range entries {
		stable[i] = entry.model
	}
	return stable
}

func locatedModelSortKey(model drV3.Foundational) string {
	if model == nil {
		return ""
	}
	path := model.GenerateJSONPath()
	keyNode := model.GetKeyNode()
	valueNode := model.GetValueNode()
	// preserve the serialized lexical ordering, including signed and wide coordinates.
	var coordinates [84]byte
	buf := appendLookupCoordinate(coordinates[:0], nodeLine(keyNode))
	buf = append(buf, ':')
	buf = appendLookupCoordinate(buf, nodeColumn(keyNode))
	buf = append(buf, '|')
	buf = appendLookupCoordinate(buf, nodeLine(valueNode))
	buf = append(buf, ':')
	buf = appendLookupCoordinate(buf, nodeColumn(valueNode))
	buf = append(buf, '|')
	typeName := reflect.TypeOf(model).String()
	var key strings.Builder
	key.Grow(len(path) + 1 + len(buf) + len(typeName))
	key.WriteString(path)
	key.WriteByte('|')
	key.Write(buf)
	key.WriteString(typeName)
	return key.String()
}

func appendLookupCoordinate(dst []byte, value int) []byte {
	var digits [20]byte
	number := strconv.AppendInt(digits[:0], int64(value), 10)
	padding := 8 - len(number)
	if number[0] == '-' {
		dst = append(dst, '-')
		number = number[1:]
	}
	for ; padding > 0; padding-- {
		dst = append(dst, '0')
	}
	return append(dst, number...)
}

func nodeLine(node *yaml.Node) int {
	if node == nil {
		return 0
	}
	return node.Line
}

func nodeColumn(node *yaml.Node) int {
	if node == nil {
		return 0
	}
	return node.Column
}

// BuildObjectLocationMap builds a map of line numbers to models in the document.
func (w *DrDocument) BuildObjectLocationMap() map[int]any {
	objectMap := make(map[int]any)
	for k, v := range w.lineObjects {
		objectMap[k] = v
	}
	return objectMap
}

// SizeCompactCards gives every graph node the size of its compact card: a
// monospaced face with 13px titles and 12.5px rows. Each node is as wide as
// the widest thing its card draws and as tall as the rows it draws, and cards
// of one type under one parent share a width when theirs are close.
//
// DrConfig.CompactCards does this at the end of a walk. Call it for a
// document walked by other code before anything else reads or serializes the
// nodes: it is not safe to run beside other use of the graph. Changes added
// afterwards keep the nodes compact.
func (w *DrDocument) SizeCompactCards() {
	drV3.SizeCompactCards(w.Nodes)
}

func (w *DrDocument) GetIndex() *index.SpecIndex {
	return w.index
}

func (w *DrDocument) walkV3(doc *v3.Document, buildGraph, useCache, renderChanges bool) *drV3.Document {
	return w.walkV3WithConfig(doc, &DrConfig{
		BuildGraph:         buildGraph,
		UseSchemaCache:     useCache,
		RenderChanges:      renderChanges,
		DeterministicPaths: false, // Default to false for backwards compatibility
	})
}

func (w *DrDocument) walkV3WithConfig(doc *v3.Document, config *DrConfig) *drV3.Document {
	if config == nil {
		config = &DrConfig{}
	}
	return w.walkV3WithConfigAndOptions(doc, config, walkOptions{
		SyncWalk:    config.SyncWalk,
		WalkWorkers: config.WalkWorkers,
	})
}

func (w *DrDocument) walkV3WithConfigAndOptions(doc *v3.Document, config *DrConfig, options walkOptions) *drV3.Document {
	if config == nil {
		config = &DrConfig{}
	}
	if shouldRunCachedWalkSynchronously(config, options) {
		options.SyncWalk = true
	}

	const objectCollectorBufferSize = drV3.DefaultWalkWorkQueueSize

	// Buffered, so the walker does not stop for a hand-off to the collector on every schema, parameter, header
	// and media type. The collector drains every buffer before it reports completion. A few dozen entries remove
	// most hand-off stalls on a large walk; larger buffers only add a fixed cost to every walk, small walks too.
	const typedCollectorBufferSize = 64
	graphBufferSize := 0
	if config.BuildGraph {
		graphBufferSize = typedCollectorBufferSize
	}
	schemaChan := make(chan *drV3.WalkedSchema, typedCollectorBufferSize)
	skippedSchemaChan := make(chan *drV3.WalkedSchema, typedCollectorBufferSize)
	parameterChan := make(chan *drV3.WalkedParam, typedCollectorBufferSize)
	headerChan := make(chan *drV3.WalkedHeader, typedCollectorBufferSize)
	mediaTypeChan := make(chan *drV3.WalkedMediaType, typedCollectorBufferSize)
	buildErrorChan := make(chan *drV3.BuildError, typedCollectorBufferSize)
	objectChan := make(chan any, objectCollectorBufferSize)
	nodeChan := make(chan *drV3.Node, graphBufferSize)
	edgeChan := make(chan *drV3.Edge, graphBufferSize)
	var schemaCache sync.Map

	wd, _ := os.Getwd()
	if wd == "/" {
		wd = ""
	}

	var canonicalPathCache sync.Map
	var canonicalPathsApplied sync.Map
	dctx := &drV3.DrContext{
		SchemaChan:            schemaChan,
		SkippedSchemaChan:     skippedSchemaChan,
		ParameterChan:         parameterChan,
		HeaderChan:            headerChan,
		MediaTypeChan:         mediaTypeChan,
		Index:                 w.index,
		ErrorChan:             buildErrorChan,
		NodeChan:              nodeChan,
		EdgeChan:              edgeChan,
		ObjectChan:            objectChan,
		V3Document:            doc,
		BuildGraph:            config.BuildGraph,
		RenderChanges:         config.RenderChanges,
		SchemaCache:           &schemaCache,
		CanonicalPathCache:    &canonicalPathCache,
		CanonicalPathsApplied: &canonicalPathsApplied,
		CircularRefs:          &drV3.CircularRefSets{},
		HashCache:             drV3.NewHashCache(),
		StorageRoot:           doc.GoLow().StorageRoot,
		Logger:                doc.Index.GetLogger(),
		UseSchemaCache:        config.UseSchemaCache,
		DeterministicPaths:    config.DeterministicPaths,
		SyncWalk:              options.SyncWalk,
		WorkingDirectory:      wd,
	}
	w.StorageRoot = doc.GoLow().StorageRoot

	drCtx := context.WithValue(context.Background(), "drCtx", dctx)

	// Create the bounded worker pool for document-level branches. Schema
	// subtrees are walked inline so a schema is fully built before it is
	// published to the schema cache.
	if !options.SyncWalk {
		workers := options.WalkWorkers
		if workers <= 0 {
			workers = drV3.DefaultWalkWorkers()
		}
		dctx.WalkPool = drV3.NewWalkPool(workers)
		defer dctx.WalkPool.Shutdown()
	}

	var schemas []*drV3.Schema
	var skippedSchemas []*drV3.Schema
	var parameters []*drV3.Parameter
	var headers []*drV3.Header
	var mediaTypes []*drV3.MediaType
	var buildErrors []*drV3.BuildError
	var nodes []*drV3.Node
	var edges []*drV3.Edge
	var refEdges []*drV3.Edge
	w.lineObjects = make(map[int][]any)
	w.linePaths = nil
	w.denseOwners = nil
	w.lineTwins = nil
	w.places = nil
	w.lineObjectPtrs = make(map[int]map[uintptr]struct{})

	done := make(chan bool)
	complete := make(chan bool)

	// ln is part of debug code, it is not used when not initialized
	//ln := make([]any, doc.Rolodex.GetFullLineCount()+1)
	var ln []any
	drDoc := &drV3.Document{}
	go func(
		sChan chan *drV3.WalkedSchema,
		skippedChan chan *drV3.WalkedSchema,
		done chan bool,
		rootSource *index.SpecIndex,
	) {
		// Scale the five position maps with the indexed document. The hint only
		// affects initial capacity. External sources still allocate on first use.
		estimatedSchemas := 0
		if rootSource != nil {
			estimatedSchemas = min(5000, len(rootSource.GetAllInlineSchemas())+len(rootSource.GetAllReferenceSchemas()))
		}
		states := foundationalCollectionStates{
			skippedSchemas: newFoundationalCollectionState(rootSource, estimatedSchemas),
			schemas:        newFoundationalCollectionState(rootSource, estimatedSchemas),
			parameters:     newFoundationalCollectionState(rootSource, estimatedSchemas/4),
			headers:        newFoundationalCollectionState(rootSource, estimatedSchemas/4),
			mediaTypes:     newFoundationalCollectionState(rootSource, estimatedSchemas/2),
		}
		// objectChan is not checked: whatever it still holds is processed after the walk.
		buffersEmpty := func() bool {
			return len(sChan) == 0 && len(skippedChan) == 0 && len(parameterChan) == 0 && len(headerChan) == 0 &&
				len(mediaTypeChan) == 0 && len(dctx.NodeChan) == 0 && len(dctx.EdgeChan) == 0 && len(buildErrorChan) == 0
		}
		walkDone := false
		for {
			if walkDone && buffersEmpty() {
				complete <- true
				return
			}
			select {
			case <-done:
				// every send has happened, but buffered items may still be waiting.
				walkDone = true
			case s := <-sChan:
				if s != nil {
					schemas = collectFoundational(
						schemas, &states.schemas, s.Schema, s.SourceIndex, s.SchemaNode)
				}
			case schema := <-skippedChan:
				if schema != nil {
					skippedSchemas = collectFoundational(
						skippedSchemas, &states.skippedSchemas,
						schema.Schema, schema.SourceIndex, schema.SchemaNode)
				}
			case p := <-parameterChan:
				if p != nil {
					parameters = collectFoundational(
						parameters, &states.parameters,
						p.Param.(*drV3.Parameter), p.SourceIndex, p.ParamNode)
				}
			case h := <-headerChan:
				if h != nil {
					headers = collectFoundational(
						headers, &states.headers,
						h.Header.(*drV3.Header), h.SourceIndex, h.HeaderNode)
				}
			case mt := <-mediaTypeChan:
				if mt != nil {
					mediaTypes = collectFoundational(
						mediaTypes, &states.mediaTypes,
						mt.MediaType.(*drV3.MediaType), mt.SourceIndex, mt.MediaTypeNode)
				}
			case nt := <-dctx.NodeChan:
				if nt != nil {
					nodes = append(nodes, nt)
				}

			case nt := <-dctx.EdgeChan:
				if nt != nil {
					if nt.Ref == "" {
						edges = append(edges, nt)
					} else {
						refEdges = append(refEdges, nt)
					}
				}

			case obj := <-objectChan:
				if obj != nil {
					w.processObject(obj, ln)
				}

			case buildError := <-buildErrorChan:
				if buildError != nil {
					buildErrors = append(buildErrors, buildError)
				}
			}
		}
	}(schemaChan, skippedSchemaChan, done, w.index)

	// PRE-POPULATE canonical paths for ALL component types BEFORE concurrent walking.
	// This must happen synchronously before any goroutines run to avoid races.
	// The cache maps *yaml.Node pointer -> canonical JSONPath (definition-site path).
	if config.DeterministicPaths && doc.Components != nil {
		// Schemas
		if doc.Components.Schemas != nil {
			for pair := doc.Components.Schemas.First(); pair != nil; pair = pair.Next() {
				if resolved := pair.Value().Schema(); resolved != nil {
					if low := resolved.GoLow(); low != nil && low.RootNode != nil {
						canonicalPathCache.Store(low.RootNode,
							"$.components.schemas['"+pair.Key()+"']")
					}
				}
			}
		}
		// Responses
		if doc.Components.Responses != nil {
			for pair := doc.Components.Responses.First(); pair != nil; pair = pair.Next() {
				if low := pair.Value().GoLow(); low != nil && low.RootNode != nil {
					canonicalPathCache.Store(low.RootNode,
						"$.components.responses['"+pair.Key()+"']")
				}
			}
		}
		// Parameters
		if doc.Components.Parameters != nil {
			for pair := doc.Components.Parameters.First(); pair != nil; pair = pair.Next() {
				if low := pair.Value().GoLow(); low != nil && low.RootNode != nil {
					canonicalPathCache.Store(low.RootNode,
						"$.components.parameters['"+pair.Key()+"']")
				}
			}
		}
		// RequestBodies
		if doc.Components.RequestBodies != nil {
			for pair := doc.Components.RequestBodies.First(); pair != nil; pair = pair.Next() {
				if low := pair.Value().GoLow(); low != nil && low.RootNode != nil {
					canonicalPathCache.Store(low.RootNode,
						"$.components.requestBodies['"+pair.Key()+"']")
				}
			}
		}
		// Headers
		if doc.Components.Headers != nil {
			for pair := doc.Components.Headers.First(); pair != nil; pair = pair.Next() {
				if low := pair.Value().GoLow(); low != nil && low.RootNode != nil {
					canonicalPathCache.Store(low.RootNode,
						"$.components.headers['"+pair.Key()+"']")
				}
			}
		}

		// Recursively pre-populate nested schema paths for all component types.
		visited := make(map[*yaml.Node]bool)

		// Schemas
		if doc.Components.Schemas != nil {
			for pair := doc.Components.Schemas.First(); pair != nil; pair = pair.Next() {
				if resolved := pair.Value().Schema(); resolved != nil {
					basePath := drV3.AppendKeySegment("$.components.schemas", pair.Key())
					prePopulateNestedSchemaPaths(&canonicalPathCache, resolved, basePath, visited, false)
				}
			}
		}

		// Responses
		if doc.Components.Responses != nil {
			for pair := doc.Components.Responses.First(); pair != nil; pair = pair.Next() {
				response := pair.Value()
				if response == nil || response.Content == nil {
					continue
				}
				basePath := drV3.AppendKeySegment("$.components.responses", pair.Key())
				prePopulateMediaTypeSchemas(&canonicalPathCache, response.Content, basePath, visited, false)
			}
		}

		// Parameters
		if doc.Components.Parameters != nil {
			for pair := doc.Components.Parameters.First(); pair != nil; pair = pair.Next() {
				parameter := pair.Value()
				if parameter == nil {
					continue
				}
				basePath := drV3.AppendKeySegment("$.components.parameters", pair.Key())
				if parameter.Schema != nil {
					populateSchemaProxyPath(&canonicalPathCache, parameter.Schema, basePath+".schema", visited, false)
				}
				if parameter.Content != nil {
					prePopulateMediaTypeSchemas(&canonicalPathCache, parameter.Content, basePath, visited, false)
				}
			}
		}

		// RequestBodies
		if doc.Components.RequestBodies != nil {
			for pair := doc.Components.RequestBodies.First(); pair != nil; pair = pair.Next() {
				requestBody := pair.Value()
				if requestBody == nil || requestBody.Content == nil {
					continue
				}
				basePath := drV3.AppendKeySegment("$.components.requestBodies", pair.Key())
				prePopulateMediaTypeSchemas(&canonicalPathCache, requestBody.Content, basePath, visited, false)
			}
		}

		// Headers
		if doc.Components.Headers != nil {
			for pair := doc.Components.Headers.First(); pair != nil; pair = pair.Next() {
				header := pair.Value()
				if header == nil {
					continue
				}
				basePath := drV3.AppendKeySegment("$.components.headers", pair.Key())
				if header.Schema != nil {
					populateSchemaProxyPath(&canonicalPathCache, header.Schema, basePath+".schema", visited, false)
				}
				if header.Content != nil {
					prePopulateMediaTypeSchemas(&canonicalPathCache, header.Content, basePath, visited, false)
				}
			}
		}

		// PathItems (OpenAPI 3.1+) - operations carry schemas via parameters,
		// request bodies, responses and nested callbacks.
		if doc.Components.PathItems != nil {
			for pair := doc.Components.PathItems.First(); pair != nil; pair = pair.Next() {
				if pi := pair.Value(); pi != nil {
					prePopulatePathItemSchemas(&canonicalPathCache, pi,
						"$.components.pathItems['"+pair.Key()+"']", visited, false)
				}
			}
		}

		// Callbacks - expression path items carry the same operation shapes.
		if doc.Components.Callbacks != nil {
			for pair := doc.Components.Callbacks.First(); pair != nil; pair = pair.Next() {
				prePopulateCallbackSchemas(&canonicalPathCache, pair.Value(),
					"$.components.callbacks['"+pair.Key()+"']", visited, false)
			}
		}
	}

	drDoc.Walk(drCtx, doc)

	done <- true
	<-complete

	// wait for any straggling objects
	for val := range objectChan {
		w.processObject(val, ln)
	}
	// the dedupe sets only guard writes during the walk; addLineObject rebuilds them if a later write arrives.
	w.lineObjectPtrs = nil
	w.finishLineIndex()

	// safe line comparator that handles nil references
	safeCmp := func(left, right *yaml.Node) bool {
		if left == nil || right == nil {
			// if nodes are nil, give precedence to left node by returning false
			return false
		}
		if left.Line == right.Line && w.isDense(left.Line) {
			return left.Column < right.Column
		}
		return left.Line < right.Line
	}
	// sort schemas by line number
	orderedFunc := func(i, j int) bool {
		return safeCmp(schemas[i].GetKeyNode(), schemas[j].GetKeyNode())
	}
	// sort skipped schemas by line number
	orderedFuncSkipped := func(i, j int) bool {
		return safeCmp(skippedSchemas[i].GetKeyNode(), skippedSchemas[j].GetKeyNode())
	}
	// same for parameters
	orderedFuncParam := func(i, j int) bool {
		return safeCmp(parameters[i].GetKeyNode(), parameters[j].GetKeyNode())
	}
	// same for headers
	orderedFuncHeader := func(i, j int) bool {
		return safeCmp(headers[i].GetKeyNode(), headers[j].GetKeyNode())
	}
	orderedFuncMediaType := func(i, j int) bool {
		return safeCmp(mediaTypes[i].GetKeyNode(), mediaTypes[j].GetKeyNode())
	}
	if len(schemas) > 0 {
		sort.Slice(schemas, orderedFunc)
	}
	if len(skippedSchemas) > 0 {
		sort.Slice(skippedSchemas, orderedFuncSkipped)
	}
	if len(parameters) > 0 {
		sort.Slice(parameters, orderedFuncParam)
	}
	if len(headers) > 0 {
		sort.Slice(headers, orderedFuncHeader)
	}
	if len(mediaTypes) > 0 {
		sort.Slice(mediaTypes, orderedFuncMediaType)
	}

	w.Schemas = schemas
	w.SkippedSchemas = skippedSchemas
	w.Parameters = parameters
	w.Headers = headers
	w.MediaTypes = mediaTypes
	w.V3Document = drDoc
	w.Nodes = nodes
	w.BuildErrors = buildErrors

	if config.BuildGraph {
		nodeIdMap, byValue, byLine := indexGraphTargets(nodes, refEdges)
		for _, edge := range refEdges {
			if edge.TargetLine > 0 {
				// The same line in a different file must never claim a YAML target.
				var target *drV3.Node
				if edge.TargetNode != nil {
					target = byValue[edge.TargetNode]
				} else {
					target = byLine[edge.TargetLine]
				}
				if target != nil {
					edge.Targets[0] = target.Id
					edge.TargetLine = 0
					edge.TargetNode = nil
					if edge.Sources[0] == edge.Targets[0] {
						continue
					}
				}
			} else if nodeIdMap[edge.Targets[0]] != nil && edge.Sources[0] == edge.Targets[0] {
				continue
			}
			edges = append(edges, edge)
		}

		// Filter in place and release the rejected pointers in the spare capacity.
		valid := func(ids []string) bool {
			for _, id := range ids {
				if nodeIdMap[id] == nil {
					return false
				}
			}
			return true
		}
		w.Edges = slices.DeleteFunc(edges, func(e *drV3.Edge) bool {
			return !valid(e.Sources) || !valid(e.Targets)
		})
		if len(w.Edges) == 0 {
			w.Edges = nil
		}

		childrenByParent := make(map[string]map[string]struct{})
		for _, n := range w.Nodes {
			if p := nodeIdMap[n.ParentId]; p != nil {
				appendGraphChild(p, n, childrenByParent)

				if n.Origin == nil {
					origin := doc.Index.GetRolodex().FindNodeOrigin(n.Value)
					if origin != nil {
						n.Origin = origin
					}
				}
			}
		}

		if config.CompactCards {
			drV3.SizeCompactCards(w.Nodes)
		}
	}

	if len(w.BuildErrors) > 0 {
		orderedFunc := func(i, j int) bool {
			return w.BuildErrors[i].SchemaProxy.GoLow().GetKeyNode().Line < w.BuildErrors[j].SchemaProxy.GoLow().GetKeyNode().Line
		}
		sort.Slice(w.BuildErrors, orderedFunc)
	}

	// clear schema cache
	drDoc.Document.Rolodex.ClearIndexCaches()

	return drDoc
}

// prePopulatePathItemSchemas seeds canonical paths for every schema reachable
// from a path item (operations, parameters, request bodies, responses,
// response headers, nested callbacks). Segment shapes mirror the walkers:
// operations are lowercase method segments, response codes are key-only
// segments under 'responses', callback expressions are key-only segments
// under the callback's own key.
func prePopulatePathItemSchemas(
	cache *sync.Map,
	pathItem *v3.PathItem,
	basePath string,
	visited map[*yaml.Node]bool,
	followRefs bool,
) {
	if cache == nil || pathItem == nil {
		return
	}
	// guard recursive callback -> pathItem chains ($ref'd path items)
	if low := pathItem.GoLow(); low != nil && low.RootNode != nil {
		if visited[low.RootNode] {
			return
		}
		visited[low.RootNode] = true
	}

	for i, param := range pathItem.Parameters {
		prePopulateParameterSchemas(cache, param, basePath+".parameters["+strconv.Itoa(i)+"]", visited, followRefs)
	}

	operations := []struct {
		method string
		op     *v3.Operation
	}{
		{"get", pathItem.Get}, {"put", pathItem.Put}, {"post", pathItem.Post},
		{"delete", pathItem.Delete}, {"options", pathItem.Options},
		{"head", pathItem.Head}, {"patch", pathItem.Patch}, {"trace", pathItem.Trace},
	}
	if followRefs {
		operations[1], operations[2] = operations[2], operations[1]
	}
	for _, entry := range operations {
		if entry.op == nil {
			continue
		}
		opPath := basePath + "." + entry.method
		for i, param := range entry.op.Parameters {
			prePopulateParameterSchemas(cache, param, opPath+".parameters["+strconv.Itoa(i)+"]", visited, followRefs)
		}
		if entry.op.RequestBody != nil && entry.op.RequestBody.Content != nil {
			prePopulateMediaTypeSchemas(cache, entry.op.RequestBody.Content, opPath+".requestBody", visited, followRefs)
		}
		if entry.op.Responses != nil && entry.op.Responses.Codes != nil {
			for pair := entry.op.Responses.Codes.First(); pair != nil; pair = pair.Next() {
				response := pair.Value()
				if response == nil {
					continue
				}
				respPath := drV3.AppendKeySegment(opPath+".responses", pair.Key())
				if response.Content != nil {
					prePopulateMediaTypeSchemas(cache, response.Content, respPath, visited, followRefs)
				}
				if response.Headers != nil {
					for hPair := response.Headers.First(); hPair != nil; hPair = hPair.Next() {
						header := hPair.Value()
						if header == nil {
							continue
						}
						headerPath := drV3.AppendKeySegment(respPath+".headers", hPair.Key())
						if header.Schema != nil {
							populateSchemaProxyPath(cache, header.Schema, headerPath+".schema", visited, followRefs)
						}
						if header.Content != nil {
							prePopulateMediaTypeSchemas(cache, header.Content, headerPath, visited, followRefs)
						}
					}
				}
			}
		}
		if entry.op.Callbacks != nil {
			for cbPair := entry.op.Callbacks.First(); cbPair != nil; cbPair = cbPair.Next() {
				prePopulateCallbackSchemas(cache, cbPair.Value(), opPath+".callbacks['"+cbPair.Key()+"']", visited, followRefs)
			}
		}
	}
}

// prePopulateCallbackSchemas seeds canonical paths for schemas under a
// callback's expression path items (expressions are key-only segments).
func prePopulateCallbackSchemas(
	cache *sync.Map,
	callback *v3.Callback,
	basePath string,
	visited map[*yaml.Node]bool,
	followRefs bool,
) {
	if cache == nil || callback == nil || callback.Expression == nil {
		return
	}
	for pair := callback.Expression.First(); pair != nil; pair = pair.Next() {
		if pi := pair.Value(); pi != nil {
			prePopulatePathItemSchemas(cache, pi, drV3.AppendKeySegment(basePath, pair.Key()), visited, followRefs)
		}
	}
}

// prePopulateParameterSchemas seeds canonical paths for a parameter's schema
// and content media types.
func prePopulateParameterSchemas(
	cache *sync.Map,
	parameter *v3.Parameter,
	basePath string,
	visited map[*yaml.Node]bool,
	followRefs bool,
) {
	if cache == nil || parameter == nil {
		return
	}
	if parameter.Schema != nil {
		populateSchemaProxyPath(cache, parameter.Schema, basePath+".schema", visited, followRefs)
	}
	if parameter.Content != nil {
		prePopulateMediaTypeSchemas(cache, parameter.Content, basePath, visited, followRefs)
	}
}

func prePopulateMediaTypeSchemas(
	cache *sync.Map,
	content *orderedmap.Map[string, *v3.MediaType],
	basePath string,
	visited map[*yaml.Node]bool,
	followRefs bool,
) {
	if cache == nil || content == nil {
		return
	}
	for pair := content.First(); pair != nil; pair = pair.Next() {
		mediaType := pair.Value()
		if mediaType == nil {
			continue
		}
		mediaPath := drV3.AppendKeySegment(basePath+".content", pair.Key())
		if mediaType.Schema != nil {
			populateSchemaProxyPath(cache, mediaType.Schema, mediaPath+".schema", visited, followRefs)
		}
		if mediaType.ItemSchema != nil {
			populateSchemaProxyPath(cache, mediaType.ItemSchema, mediaPath+".itemSchema", visited, followRefs)
		}
		prePopulateEncodingSchemas(cache, mediaPath, visited, followRefs, mediaType.Encoding, mediaType.PrefixEncoding, mediaType.ItemEncoding)
	}
}

func prePopulateEncodingSchemas(cache *sync.Map, path string, visited map[*yaml.Node]bool, followRefs bool,
	named *orderedmap.Map[string, *v3.Encoding], prefix []*v3.Encoding, item *v3.Encoding,
) {
	visit := func(enc *v3.Encoding, base string) {
		if enc == nil {
			return
		}
		// The walker puts the header key directly under the part, without ".headers".
		for key, header := range enc.Headers.FromOldest() {
			if header == nil {
				continue
			}
			headerPath := drV3.AppendKeySegment(base, key)
			if header.Schema != nil {
				populateSchemaProxyPath(cache, header.Schema, headerPath+".schema", visited, followRefs)
			}
			if header.Content != nil {
				prePopulateMediaTypeSchemas(cache, header.Content, headerPath, visited, followRefs)
			}
		}
		prePopulateEncodingSchemas(cache, base, visited, followRefs, enc.Encoding, enc.PrefixEncoding, enc.ItemEncoding)
	}
	for key, part := range named.FromOldest() {
		visit(part, drV3.AppendKeySegment(path+".encoding", key))
	}
	for i, part := range prefix {
		visit(part, path+".prefixEncoding["+strconv.Itoa(i)+"]")
	}
	if item != nil {
		visit(item, path+".itemEncoding")
	}
}

func prePopulateNestedSchemaPaths(
	cache *sync.Map,
	schema *highbase.Schema,
	basePath string,
	visited map[*yaml.Node]bool,
	followRefs bool,
) {
	// This walks libopenapi highbase.Schema objects before doctor v3.Schema
	// cache aliases exist, so alias-safe *ForRead accessors do not apply here.
	if cache == nil || schema == nil {
		return
	}

	if schema.Properties != nil {
		for pair := schema.Properties.First(); pair != nil; pair = pair.Next() {
			path := drV3.AppendKeySegment(basePath+".properties", pair.Key())
			populateSchemaProxyPath(cache, pair.Value(), path, visited, followRefs)
		}
	}

	for i, proxy := range schema.AllOf {
		path := drV3.AppendIndexSegment(basePath, "allOf", i)
		populateSchemaProxyPath(cache, proxy, path, visited, followRefs)
	}
	for i, proxy := range schema.OneOf {
		path := drV3.AppendIndexSegment(basePath, "oneOf", i)
		populateSchemaProxyPath(cache, proxy, path, visited, followRefs)
	}
	for i, proxy := range schema.AnyOf {
		path := drV3.AppendIndexSegment(basePath, "anyOf", i)
		populateSchemaProxyPath(cache, proxy, path, visited, followRefs)
	}
	for i, proxy := range schema.PrefixItems {
		path := drV3.AppendIndexSegment(basePath, "prefixItems", i)
		populateSchemaProxyPath(cache, proxy, path, visited, followRefs)
	}

	populateSchemaProxyPath(cache, schema.Not, basePath+".not", visited, followRefs)
	populateSchemaProxyPath(cache, schema.Contains, basePath+".contains", visited, followRefs)
	populateSchemaProxyPath(cache, schema.If, basePath+".if", visited, followRefs)
	populateSchemaProxyPath(cache, schema.Then, basePath+".then", visited, followRefs)
	populateSchemaProxyPath(cache, schema.Else, basePath+".else", visited, followRefs)
	populateSchemaProxyPath(cache, schema.PropertyNames, basePath+".propertyNames", visited, followRefs)
	populateSchemaProxyPath(cache, schema.UnevaluatedItems, basePath+".unevaluatedItems", visited, followRefs)
	populateSchemaProxyPath(cache, schema.ContentSchema, basePath+".contentSchema", visited, followRefs)

	if schema.Items != nil && schema.Items.IsA() && schema.Items.A != nil {
		populateSchemaProxyPath(cache, schema.Items.A, basePath+".items", visited, followRefs)
	}
	if schema.AdditionalProperties != nil && schema.AdditionalProperties.IsA() && schema.AdditionalProperties.A != nil {
		populateSchemaProxyPath(cache, schema.AdditionalProperties.A, basePath+".additionalProperties", visited, followRefs)
	}
	if schema.UnevaluatedProperties != nil && schema.UnevaluatedProperties.IsA() && schema.UnevaluatedProperties.A != nil {
		populateSchemaProxyPath(cache, schema.UnevaluatedProperties.A, basePath+".unevaluatedProperties", visited, followRefs)
	}

	if schema.DependentSchemas != nil {
		for pair := schema.DependentSchemas.First(); pair != nil; pair = pair.Next() {
			path := drV3.AppendKeySegment(basePath+".dependentSchemas", pair.Key())
			populateSchemaProxyPath(cache, pair.Value(), path, visited, followRefs)
		}
	}
	if schema.PatternProperties != nil {
		for pair := schema.PatternProperties.First(); pair != nil; pair = pair.Next() {
			path := drV3.AppendKeySegment(basePath+".patternProperties", pair.Key())
			populateSchemaProxyPath(cache, pair.Value(), path, visited, followRefs)
		}
	}
}

func populateSchemaProxyPath(
	cache *sync.Map,
	proxy *highbase.SchemaProxy,
	path string,
	visited map[*yaml.Node]bool,
	followRefs bool,
) {
	if cache == nil || proxy == nil {
		return
	}
	if proxy.IsReference() && !followRefs {
		return
	}

	resolved := proxy.Schema()
	if resolved == nil {
		return
	}
	low := resolved.GoLow()
	if low == nil || low.RootNode == nil {
		return
	}

	root := low.RootNode
	if visited[root] {
		return
	}

	cache.LoadOrStore(root, path)
	visited[root] = true
	prePopulateNestedSchemaPaths(cache, resolved, path, visited, followRefs)
}

func (w *DrDocument) processObject(obj any, ln []any) {
	if hs, ll := obj.(drV3.HasSize); ll {
		if f, lt := obj.(drV3.Foundational); lt {
			// the size is only stored on a graph node, so skip computing it when no graph is built.
			if node := f.GetNode(); node != nil {
				he, wi := hs.GetSize()
				node.Width = wi
				node.Height = he
			}
		}
	}
	if hv, ok := obj.(HasValue); ok {
		if gl, ll := hv.GetValue().(high.GoesLowUntyped); ll {
			lowValue := gl.GoLowUntyped()
			if nm, ko := lowValue.(low.HasNodes); ko {
				if !isNilInterface(nm) {
					if isReferencedValue(lowValue) {
						return
					}
					for _, line := range nodeLines(nm) {
						w.addLineObject(line, obj, ln)
					}
				}
			}
		} else {
			if fn, ko := obj.(drV3.Foundational); ko {
				kn := fn.GetKeyNode()
				if kn != nil {
					w.addLineObject(kn.Line, obj, ln)
				}
			}
		}
	}
}

// nodeLines returns the line numbers of the nodes a low-level model holds. For libopenapi's own models,
// GetNodeLines gives the same lines as GetNodes, including the single line 0 for an empty map, without building a
// map and a slice for every line. Other types may override GetNodes, so they keep it.
func nodeLines(nm low.HasNodes) []int {
	if lines, ok := nm.(interface{ GetNodeLines() []int }); ok && isLibopenapiType(nm) {
		return lines.GetNodeLines()
	}
	nodes := nm.GetNodes()
	lines := make([]int, 0, len(nodes))
	for line := range nodes {
		lines = append(lines, line)
	}
	return lines
}

// isLibopenapiType reports whether value's type is declared in libopenapi. Only *low.NodeMap implements GetNodes
// there, so none of its types override it.
func isLibopenapiType(value any) bool {
	t := reflect.TypeOf(value)
	if t == nil {
		return false
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return strings.HasPrefix(t.PkgPath(), "github.com/pb33f/libopenapi/")
}

// A graph can have many more nodes than reference targets. Reserve entries
// only for requested positions. The first non-reference owner wins.
func indexGraphTargets(nodes []*drV3.Node, refs []*drV3.Edge) (map[string]*drV3.Node, map[*yaml.Node]*drV3.Node, map[int]*drV3.Node) {
	ids := make(map[string]*drV3.Node, len(nodes))
	values := make(map[*yaml.Node]*drV3.Node)
	lines := make(map[int]*drV3.Node)
	for _, edge := range refs {
		if edge.TargetLine > 0 {
			if edge.TargetNode != nil {
				values[edge.TargetNode] = nil
			} else {
				lines[edge.TargetLine] = nil
			}
		}
	}
	for _, n := range nodes {
		ids[n.Id] = n
		value, needValue := values[n.Value]
		line, needLine := lines[n.ValueLine]
		if (!needValue || value != nil) && (!needLine || line != nil) {
			continue
		}
		if isReferenceInstance(n.GetInstance()) {
			continue
		}
		if needValue && value == nil {
			values[n.Value] = n
		}
		if needLine && line == nil {
			lines[n.ValueLine] = n
		}
	}
	return ids, values, lines
}

// Scan short sibling lists directly. Promote only high fan-out parents to a set.
func appendGraphChild(parent, child *drV3.Node, sets map[string]map[string]struct{}) {
	const linearLimit = 8
	if len(parent.Children) < linearLimit {
		for _, existing := range parent.Children {
			if existing != nil && existing.Id == child.Id {
				return
			}
		}
	} else {
		seen := sets[parent.Id]
		if seen == nil {
			seen = make(map[string]struct{}, len(parent.Children)+1)
			for _, existing := range parent.Children {
				if existing != nil {
					seen[existing.Id] = struct{}{}
				}
			}
			sets[parent.Id] = seen
		}
		if _, exists := seen[child.Id]; exists {
			return
		}
		seen[child.Id] = struct{}{}
	}
	parent.Children = append(parent.Children, child)
}

func isReferenceInstance(instance any) bool {
	goesLow, ok := instance.(high.GoesLowUntyped)
	return ok && isReferencedValue(goesLow.GoLowUntyped())
}

func isReferencedValue(value any) bool {
	referenced, ok := value.(low.IsReferenced)
	return ok && !isNilInterface(referenced) && referenced.IsReference()
}

func isNilInterface(value any) bool {
	if value == nil {
		return true
	}

	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}

func (w *DrDocument) addLineObject(line int, obj any, ln []any) {
	if w.lineObjects == nil {
		w.lineObjects = make(map[int][]any)
	}
	ptr := objectIdentity(obj)
	objects := w.lineObjects[line]

	if objects == nil {
		w.lineObjects[line] = []any{obj}
		if ln != nil {
			ln[line] = w.lineObjects[line]
		}
		return
	}

	if ptr != 0 {
		ptrs := w.lineObjectPtrs[line]
		if ptrs == nil {
			// avoid a map until a distinct pointer arrives on this line.
			var identityScratch [1]uintptr
			identities := identityScratch[:0]
			for _, existing := range objects {
				existingPtr := objectIdentity(existing)
				if existingPtr == ptr {
					return
				}
				if existingPtr != 0 {
					identities = append(identities, existingPtr)
				}
			}
			if w.lineObjectPtrs == nil {
				w.lineObjectPtrs = make(map[int]map[uintptr]struct{})
			}
			ptrs = make(map[uintptr]struct{}, len(objects))
			for _, existingPtr := range identities {
				ptrs[existingPtr] = struct{}{}
			}
			w.lineObjectPtrs[line] = ptrs
		}
		if _, exists := ptrs[ptr]; exists {
			return
		}
	}

	path := obj.(drV3.Foundational).GenerateJSONPath()
	if ptr != 0 {
		w.lineObjectPtrs[line][ptr] = struct{}{}
	}
	if len(objects) < denseLineSize {
		for _, existing := range objects {
			if f, ok := existing.(drV3.Foundational); ok && f.GenerateJSONPath() == path {
				w.addLineTwin(line, obj)
				return
			}
		}
	} else {
		// A single JSON line can contain every model in the document.
		paths := w.linePaths[line]
		if paths == nil {
			if w.linePaths == nil {
				w.linePaths = make(map[int]map[string]struct{})
			}
			paths = make(map[string]struct{}, len(objects)+1)
			for _, existing := range objects {
				if f, ok := existing.(drV3.Foundational); ok {
					paths[f.GenerateJSONPath()] = struct{}{}
				}
			}
			w.linePaths[line] = paths
		}
		if _, ok := paths[path]; ok {
			w.addLineTwin(line, obj)
			return
		}
		paths[path] = struct{}{}
	}
	w.lineObjects[line] = append(objects, obj)
}

func objectIdentity(obj any) uintptr {
	if obj == nil {
		return 0
	}
	value := reflect.ValueOf(obj)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return 0
	}
	return value.Pointer()
}

func (w *DrDocument) BuildGraphMap() map[int]string {
	graphMap := make(map[int]string)
	graphLocationMap := w.BuildObjectLocationMap()
	for i, gi := range graphLocationMap {
		if d, k := gi.([]interface{}); k {
			for _, t := range d {
				if f, p := t.(drV3.Foundational); p {
					if f != nil {
						if f.GetNode() != nil {
							graphMap[i] = f.GetNode().Id
						}
					}
				}
			}
		}
		if f, k := gi.(drV3.Foundational); k {
			if f != nil {
				if f.GetNode() != nil {
					graphMap[i] = f.GetNode().Id
				}
			}
		}
	}
	return graphMap
}

func SanitizeGraph(nodes []*drV3.Node, santizePaths []string) {
	if nodes == nil {
		return
	}
	dive(nodes, 0, 10000, 0, 999999, santizePaths)
}

func dive(n []*drV3.Node, depth, limit, count, countLimit int, santizePaths []string) {
	if count >= countLimit {
		return
	}
	for _, node := range n {
		node.RenderChanges = true
		node.RenderProps = true
		node.RenderProblems = false
		//node.DrInstance = nil
		//node.Children = nil
		if len(node.Changes) > 0 {
			for _, ch := range node.Changes {
				for _, c := range ch.GetPropertyChanges() {
					if c.Context != nil {
						for _, p := range santizePaths {
							c.Context.DocumentLocation = strings.Replace(c.Context.DocumentLocation, p, "", 1)
						}
					}
				}
			}
		}

		if node.Origin != nil {
			o := node.Origin
			if o.AbsoluteLocation != "" {
				for _, p := range santizePaths {
					if strings.Contains(o.AbsoluteLocation, p) {
						if p != "" && p != "/" {
							o.AbsoluteLocation = strings.Replace(o.AbsoluteLocation, p, "", 1)
						}
					}
				}
			}
		}

		if node.DrInstance != nil {
			if f, ok := node.DrInstance.(drV3.AcceptsRuleResults); ok {
				if node.RenderProblems && len(f.GetRuleFunctionResults()) > 0 {
					for _, p := range f.GetRuleFunctionResults() {
						if p.Origin != nil {
							for _, sp := range santizePaths {
								p.Origin.AbsoluteLocation = strings.Replace(p.Origin.AbsoluteLocation, sp, "", 1)
							}
						}
					}
				}
			}
		}

		if node.Children != nil && depth < limit {
			dive(node.Children, depth+1, limit, count+1, countLimit, santizePaths)
		}
		if depth >= limit {
			node.Children = nil
		}
	}
	depth--
}
