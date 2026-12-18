// Copyright 2024 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package v3

import (
	"context"

	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
)

type Encoding struct {
	Value          *v3.Encoding
	Encoding       *orderedmap.Map[string, *Encoding]
	PrefixEncoding []*Encoding
	ItemEncoding   *Encoding
	Headers        *orderedmap.Map[string, *Header]
	Foundation
}

func (e *Encoding) Walk(ctx context.Context, encoding *v3.Encoding) {

	drCtx := GetDrContext(ctx)

	e.Value = encoding
	label := e.Key
	if label == "" {
		label = e.GetPathSegment()
	}
	e.BuildNodesAndEdges(ctx, label, "encoding", encoding, e)
	e.Encoding, e.PrefixEncoding, e.ItemEncoding = walkEncodings(ctx, e, encoding.Encoding, encoding.PrefixEncoding, encoding.ItemEncoding)

	if encoding.Headers != nil && encoding.Headers.Len() > 0 {
		headers := orderedmap.New[string, *Header]()
		lowHeadFinder := newLowNodeFinder(encoding.GoLow().Headers.Value)
		for headerPairs := encoding.Headers.First(); headerPairs != nil; headerPairs = headerPairs.Next() {
			h := &Header{}
			h.Parent = e
			// Key only, deliberately NO SetPathSegment: encoding headers render
			// as encoding['prop']['name'] (no 'headers' segment). The canonical
			// path pre-population (model/walk_model.go prePopulateMediaTypeSchemas)
			// mirrors this shape - change both together or DeterministicPaths
			// paths desynchronize.
			h.Key = headerPairs.Key()
			if keyNode, valueNode, ok := lowHeadFinder.find(h.Key); ok {
				h.KeyNode = keyNode
				h.ValueNode = valueNode
			}
			v := headerPairs.Value()
			h.NodeParent = e
			drCtx.RunWalk(func() { h.Walk(ctx, v) })
			headers.Set(headerPairs.Key(), h)
		}
		e.Headers = headers
	}
	drCtx.ObjectChan <- e
}

func (e *Encoding) GetValue() any {
	return e.Value
}

func (e *Encoding) Travel(ctx context.Context, tardis Tardis) {
	tardis.Visit(ctx, e)
}

// Both Media Type and Encoding objects can own named and positional parts.
func walkEncodings(ctx context.Context, parent Foundational, named *orderedmap.Map[string, *v3.Encoding], prefix []*v3.Encoding, item *v3.Encoding) (*orderedmap.Map[string, *Encoding], []*Encoding, *Encoding) {
	if orderedmap.Len(named) == 0 && len(prefix) == 0 && item == nil {
		return nil, nil, nil
	}
	drCtx := GetDrContext(ctx)
	walk := func(v *v3.Encoding, segment, key string, index *int) *Encoding {
		if v == nil {
			return nil
		}
		e := &Encoding{}
		e.Parent, e.NodeParent = parent, parent
		e.SetPathSegment(segment)
		e.Key, e.Index, e.IsIndexed = key, index, index != nil
		if low := v.GoLow(); low != nil {
			e.KeyNode, e.ValueNode = low.KeyNode, low.RootNode
		}
		drCtx.RunWalk(func() { e.Walk(ctx, v) })
		return e
	}
	var byName *orderedmap.Map[string, *Encoding]
	if orderedmap.Len(named) > 0 {
		byName = orderedmap.New[string, *Encoding]()
		for k, v := range named.FromOldest() {
			byName.Set(k, walk(v, "encoding", k, nil))
		}
	}
	var positions []*Encoding
	if len(prefix) > 0 {
		positions = make([]*Encoding, len(prefix))
		for i, v := range prefix {
			positions[i] = walk(v, "prefixEncoding", "", &i)
		}
	}
	return byName, positions, walk(item, "itemEncoding", "", nil)
}
