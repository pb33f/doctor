// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"slices"
	"strings"
	"sync"

	drV3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/high"
	"github.com/pb33f/libopenapi/datamodel/low"
	"github.com/pb33f/libopenapi/index"
)

// linePlaces finds the models at a node when its line cannot tell them apart. A contract written as JSON on one line
// has every model on that line, so "the models on the line of this node" is the whole document.
//
// A place is what would share a line if every member of an object and every item of a list had a line of its own: a
// key with its value, or a list item. A contract on one line then gives the same models as the same contract
// written over many.
//
// It is built on the first lookup that needs it. Most documents never do.
type linePlaces struct {
	once    sync.Once
	lines   map[int][]any // every model on each dense line, with the ones lineObjects leaves out
	byNode  map[*yaml.Node][]int32
	byPlace map[linePlace][]int32
}

type linePlace struct{ line, column int }

func placeOf(node *yaml.Node) linePlace { return linePlace{node.Line, node.Column} }

// addLineTwin keeps a model whose path another model on the line already has, such as a schema beside its proxy. The
// line needs only one of them, but on a dense line they can be at different places.
func (w *DrDocument) addLineTwin(line int, obj any) {
	if w.lineTwins == nil {
		w.lineTwins = make(map[int][]any)
	}
	w.lineTwins[line] = append(w.lineTwins[line], obj)
}

// findDenseLines keeps what the dense lines need to be looked up by place, and drops what only the walk needed.
func (w *DrDocument) findDenseLines() {
	twins := w.lineTwins
	w.lineTwins, w.places = nil, nil

	dense := make(map[int][]any)
	add := func(line int) {
		if objects := w.lineObjects[line]; len(objects) > 0 && dense[line] == nil {
			dense[line] = append(slices.Clone(objects), twins[line]...)
		}
	}
	for line, objects := range w.lineObjects {
		if len(objects) > denseLineSize {
			add(line)
		}
	}
	// A small contract on one line has the same trouble as a large one.
	for _, root := range w.sourceRoots() {
		if onOneLine(root) {
			add(root.Line)
		}
	}
	if len(dense) > 0 {
		w.places = &linePlaces{lines: dense}
	}
}

// sourceRoots returns the root node of every file in the document.
func (w *DrDocument) sourceRoots() []*yaml.Node {
	if w.index == nil {
		return nil
	}
	indexes := []*index.SpecIndex{w.index}
	if rolodex := w.index.GetRolodex(); rolodex != nil {
		indexes = append(indexes, rolodex.GetRootIndex())
		indexes = append(indexes, rolodex.GetIndexes()...)
	}
	var roots []*yaml.Node
	for _, idx := range indexes {
		if idx == nil {
			continue
		}
		if root := idx.GetRootNode(); root != nil && !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	return roots
}

// onOneLine reports whether the last thing in a file is on the line of the first.
func onOneLine(root *yaml.Node) bool {
	node, seen := root, make(map[*yaml.Node]bool)
	for node.Line == root.Line && len(node.Content) > 0 && !seen[node] {
		seen[node] = true
		node = node.Content[len(node.Content)-1]
	}
	return node.Line == root.Line
}

// isDense reports whether a line is looked up by place.
func (w *DrDocument) isDense(line int) bool {
	return w.places != nil && w.places.lines[line] != nil
}

// objectsAt returns the models on the line of node, or only the ones at its place when the line is dense.
func (w *DrDocument) objectsAt(node *yaml.Node) []any {
	if node == nil {
		return nil
	}
	if !w.isDense(node.Line) {
		return w.lineObjects[node.Line]
	}
	places := w.places
	places.once.Do(func() { places.build(w.sourceRoots()) })
	// A caller can hold a node of another parse of the same file, which only its position identifies.
	found, ok := places.byNode[node]
	if !ok {
		found = places.byPlace[placeOf(node)]
	}
	if len(found) == 0 {
		return nil
	}
	objects := make([]any, len(found))
	for i, at := range found {
		objects[i] = places.lines[node.Line][at]
	}
	return objects
}

// sameLine reports whether two nodes share a line, or a position when the line is dense.
func (w *DrDocument) sameLine(a, b *yaml.Node) bool {
	if a == nil || b == nil || a.Line != b.Line {
		return false
	}
	return a.Column == b.Column || !w.isDense(a.Line)
}

func (p *linePlaces) build(roots []*yaml.Node) {
	var document *yaml.Node // the mapping the document is made from, which its model does not carry
	if len(roots) > 0 {
		document = roots[0]
		if document.Kind == yaml.DocumentNode && len(document.Content) > 0 {
			document = document.Content[0]
		}
	}
	p.byNode = make(map[*yaml.Node][]int32)
	// Only a model with nodes on several lines is worth remembering between them.
	several := make(map[uintptr]map[int][]*yaml.Node)
	for line, objects := range p.lines {
		for i, object := range objects {
			put := func(node *yaml.Node) {
				if node == nil || node.Line != line {
					return
				}
				if at := p.byNode[node]; len(at) == 0 || at[len(at)-1] != int32(i) {
					p.byNode[node] = append(at, int32(i))
				}
			}
			id := objectIdentity(object)
			nodes, known := several[id]
			if !known {
				if nodes = indexedNodes(object); len(nodes) > 1 && id != 0 {
					several[id] = nodes
				}
			}
			putNodes(object, document, nodes[line], put)
		}
	}
	paired := make(map[*yaml.Node]bool)
	for _, root := range roots {
		p.pair(root, paired)
	}
	p.byPlace = make(map[linePlace][]int32, len(p.byNode))
	for node, at := range p.byNode {
		p.byPlace[placeOf(node)] = mergeOrdered(p.byPlace[placeOf(node)], at)
	}
}

// pair gives a key and its value on the same dense line the models of both. A document with its references filled in can
// hold a node many times, or inside itself, so each is taken once.
func (p *linePlaces) pair(node *yaml.Node, paired map[*yaml.Node]bool) {
	if paired[node] {
		return
	}
	paired[node] = true
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.Line != value.Line || p.lines[key.Line] == nil {
				continue
			}
			if at := mergeOrdered(p.byNode[key], p.byNode[value]); len(at) > 0 {
				p.byNode[key], p.byNode[value] = at, at
			}
		}
	}
	for _, child := range node.Content {
		if len(child.Content) > 0 {
			p.pair(child, paired)
		}
	}
}

// mergeOrdered joins two ascending lists without repeats. It never writes to either.
func mergeOrdered(a, b []int32) []int32 {
	if len(a) == 0 || slices.Equal(a, b) {
		return b
	}
	if len(b) == 0 {
		return a
	}
	merged := make([]int32, 0, len(a)+len(b))
	merged = append(append(merged, a...), b...)
	slices.Sort(merged)
	return slices.Compact(merged)
}

// putNodes puts a model at the nodes that would have put it in the line index had each been on a line of its own: its
// indexed nodes, the keys it is written with, and the plain values it holds. A low-level model keeps its nodes by line,
// and most replace one another when they share it, so the rest have to be read from the source.
func putNodes(object any, document *yaml.Node, indexed []*yaml.Node, put func(*yaml.Node)) {
	root := lowRootNode(object)
	if _, ok := object.(*drV3.Document); ok {
		root = document
	}
	paths, isPaths := object.(*drV3.Paths)
	if isPaths {
		put(paths.GetKeyNode())
	}
	// What an extension holds is indexed at the line of its key, which has only the key and the value on it.
	var extended map[*yaml.Node]bool

	if root != nil && root.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(root.Content); i += 2 {
			key, value := root.Content[i], root.Content[i+1]
			extension := strings.HasPrefix(key.Value, "x-")
			if isPaths && !extension {
				continue // a path belongs to its own item
			}
			put(key)
			put(value)
			switch {
			case extension && len(value.Content) > 0:
				if extended == nil {
					extended = make(map[*yaml.Node]bool)
				}
				eachNode(value.Content, func(node *yaml.Node) { extended[node] = true })
			case holdsNames(object, key.Value):
				for _, name := range value.Content {
					if len(name.Content) == 0 {
						put(name)
					}
				}
			case holdsPlainValue(object, key.Value):
				eachNode(value.Content, put)
			}
		}
	}
	for _, node := range indexed {
		if !extended[node] {
			put(node)
		}
	}
}

// eachNode visits nodes and everything in them. It goes into each only once, see pair.
func eachNode(nodes []*yaml.Node, visit func(*yaml.Node)) {
	var entered map[*yaml.Node]bool
	var walk func([]*yaml.Node)
	walk = func(nodes []*yaml.Node) {
		for _, node := range nodes {
			visit(node)
			if len(node.Content) == 0 || entered[node] {
				continue
			}
			if entered == nil {
				entered = make(map[*yaml.Node]bool)
			}
			entered[node] = true
			walk(node.Content)
		}
	}
	walk(nodes)
}

// holdsNames reports whether a model is found at the names under one of its keys, beside what each name holds.
func holdsNames(object any, key string) bool {
	switch object.(type) {
	case *drV3.Schema:
		return key == "properties" || key == "patternProperties" || key == "dependentSchemas"
	case *drV3.Header:
		return key == "example"
	}
	return false
}

// holdsPlainValue reports whether everything under a key of a model belongs to that model.
func holdsPlainValue(object any, key string) bool {
	switch object.(type) {
	case *drV3.Discriminator, *drV3.SecurityRequirement, *drV3.ServerVariable:
		return true
	case *drV3.Schema:
		return key == "required" || key == "enum" || key == "example" || key == "examples"
	case *drV3.Example:
		return key == "value" || key == "dataValue"
	case *drV3.MediaType:
		return key == "example"
	case *drV3.Operation:
		return key == "tags"
	case *drV3.Link:
		return key == "parameters"
	case *drV3.OAuthFlow:
		return key == "scopes"
	}
	return false
}

// indexedNodes returns the nodes that put a model in the line index, by line. See processObject.
func indexedNodes(object any) map[int][]*yaml.Node {
	valued, ok := object.(HasValue)
	if !ok {
		return nil
	}
	if goesLow, ok := valued.GetValue().(high.GoesLowUntyped); ok {
		if nodes, ok := goesLow.GoLowUntyped().(low.HasNodes); ok && !isNilInterface(nodes) {
			return nodes.GetNodes()
		}
		return nil
	}
	if model, ok := object.(drV3.Foundational); ok {
		if key := model.GetKeyNode(); key != nil {
			return map[int][]*yaml.Node{key.Line: {key}}
		}
	}
	return nil
}
