// Copyright 2024 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package v3

import (
	"context"

	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
)

type MediaType struct {
	Value          *v3.MediaType
	SchemaProxy    *SchemaProxy
	ItemSchema     *SchemaProxy
	ItemEncoding   *Encoding
	PrefixEncoding []*Encoding
	Examples       *orderedmap.Map[string, *Example]
	Encoding       *orderedmap.Map[string, *Encoding]
	Foundation
}

func (m *MediaType) Walk(ctx context.Context, mediaType *v3.MediaType) {

	drCtx := GetDrContext(ctx)

	m.Value = mediaType
	m.BuildNodesAndEdges(ctx, m.Key, "mediaType", mediaType, m)

	walkSchema := func(segment string, value *base.SchemaProxy) *SchemaProxy {
		if value == nil {
			return nil
		}
		s := &SchemaProxy{Value: value}
		s.ValueNode = value.GoLow().GetValueNode()
		s.KeyNode = value.GetSchemaKeyNode()
		s.Parent = m
		s.SetPathSegment(segment)
		s.NodeParent = m
		drCtx.RunWalk(func() { s.Walk(ctx, value, 0) })
		return s
	}
	m.SchemaProxy = walkSchema("schema", mediaType.Schema)
	m.ItemSchema = walkSchema("itemSchema", mediaType.ItemSchema)

	if mediaType.Examples != nil && mediaType.Examples.Len() > 0 {
		examples := orderedmap.New[string, *Example]()
		lowExamplesFinder := newLowNodeFinder(mediaType.GoLow().Examples.Value)
		for mediaTypePairs := mediaType.Examples.First(); mediaTypePairs != nil; mediaTypePairs = mediaTypePairs.Next() {
			e := &Example{}
			e.Parent = m
			e.SetPathSegment("examples")
			e.Key = mediaTypePairs.Key()
			v := mediaTypePairs.Value()
			var refString string
			if lowPair, ok := lowExamplesFinder.findPair(e.Key); ok {
				e.KeyNode = lowPair.Key().KeyNode
				e.ValueNode = lowPair.Value().ValueNode
				if lowPair.Value().IsReference() {
					refString = lowPair.Value().GetReference()
				}
			}
			e.Value = v
			e.NodeParent = m
			example := e
			ref := refString
			drCtx.RunWalk(func() {
				walkCtx := drCtx.WalkContextForRef(ctx, ref != "")
				example.Walk(walkCtx, v)
				if ref != "" && m.GetNode() != nil {
					if !drCtx.BuildRefEdgeByLine(ctx, &m.Foundation, ref) && example.GetNode() != nil {
						m.BuildReferenceEdge(ctx, m.GetNode().Id, example.GetNode().Id, ref, "")
					}
				}
			})
			examples.Set(mediaTypePairs.Key(), e)
		}
		m.Examples = examples
	}

	m.Encoding, m.PrefixEncoding, m.ItemEncoding = walkEncodings(ctx, m, mediaType.Encoding, mediaType.PrefixEncoding, mediaType.ItemEncoding)

	if mediaType.GoLow().IsReference() {
		BuildReference(drCtx, mediaType.GoLow())
		if drCtx.BuildGraph && m.GetNode() != nil {
			refString := mediaType.GoLow().GetReference()
			drCtx.BuildRefEdgeByLine(ctx, &m.Foundation, refString)
		}
	}

	drCtx.MediaTypeChan <- &WalkedMediaType{
		MediaType:     m,
		MediaTypeNode: mediaType.GoLow().RootNode,
		SourceIndex:   mediaType.GoLow().GetIndex(),
	}

	drCtx.ObjectChan <- m
}

func (m *MediaType) GetValue() any {
	return m.Value
}

func (m *MediaType) GetSize() (height, width int) {
	width = WIDTH
	height = HEIGHT

	if m.Key != "" {
		if len(m.Key) > HEIGHT-15 {
			width += (len(m.Key) - (HEIGHT - 15)) * 15
		}
	}

	if m.Value.Encoding != nil && m.Value.Encoding.Len() > 0 {
		height += HEIGHT
	}

	if m.Value.Extensions != nil && m.Value.Extensions.Len() > 0 {
		height += HEIGHT
	}

	if m.Value.Schema != nil && m.Value.Schema.Schema() != nil && len(m.Value.Schema.Schema().Type) > 0 {
		if !m.Value.Schema.IsReference() {
			width += len(m.Value.Schema.Schema().Type) * 50
			sh, sw := ParseSchemaSize(m.Value.Schema.Schema())
			height += sh
			if width < sw {
				width = sw
			}
		}
	}

	if m.Value.Schema != nil && m.Value.Schema.Schema() != nil && len(m.Value.Schema.Schema().Type) <= 0 {
		if !m.Value.Schema.IsReference() {
			sh, sw := ParseSchemaSize(m.Value.Schema.Schema())
			height += sh
			if width < sw {
				width = sw
			}
		}
	}

	if len(m.Changes) > 0 {
		for _, change := range m.Changes {
			if len(change.GetPropertyChanges()) > 0 {
				height += HEIGHT
				break
			}
		}
	}

	return height, width
}

func (m *MediaType) Travel(ctx context.Context, tardis Tardis) {
	tardis.Visit(ctx, m)
}
