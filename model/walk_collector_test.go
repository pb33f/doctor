// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"os"
	"sort"
	"testing"

	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel/low"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// nodesOnly has GetNodes but no GetNodeLines, like a custom HasNodes implementation.
type nodesOnly struct{ nodes map[int][]*yaml.Node }

func (n nodesOnly) GetNodes() map[int][]*yaml.Node { return n.nodes }

func TestNodeLines_MatchesGetNodes(t *testing.T) {
	nm := &low.NodeMap{Nodes: &low.NodeLines{}}
	assert.Equal(t, []int{0}, nodeLines(nm), "an empty map reports line 0, as GetNodes does")

	nm.AddNode(7, &yaml.Node{Line: 7})
	nm.AddNode(3, &yaml.Node{Line: 3})
	got := nodeLines(nm)
	sort.Ints(got)
	assert.Equal(t, []int{3, 7}, got)

	// a type outside libopenapi keeps its own GetNodes, even when it also has GetNodeLines
	custom := nodesOnly{nodes: map[int][]*yaml.Node{4: nil, 9: nil}}
	got = nodeLines(custom)
	sort.Ints(got)
	assert.Equal(t, []int{4, 9}, got)
}

func TestSameRootShape(t *testing.T) {
	a := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x", Line: 2, Column: 3}
	b := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x", Line: 2, Column: 3}
	assert.True(t, sameRootShape(a, b))
	assert.True(t, sameRootShape(nil, nil))
	assert.False(t, sameRootShape(a, nil))
	for _, changed := range []yaml.Node{
		{Tag: "!!str", Value: "x", Line: 9, Column: 3},
		{Tag: "!!str", Value: "x", Line: 2, Column: 9},
		{Tag: "!!int", Value: "x", Line: 2, Column: 3},
		{Tag: "!!str", Value: "y", Line: 2, Column: 3},
	} {
		assert.False(t, sameRootShape(a, &changed))
	}
}

// The walk releases its pointer dedupe sets. A line object added afterwards must still be deduplicated.
func TestAddLineObject_AfterWalkStillDeduplicates(t *testing.T) {
	spec, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)
	document, err := libopenapi.NewDocument(spec)
	require.NoError(t, err)
	v3Doc, err := document.BuildV3Model()
	require.NoError(t, err)
	walker := NewDrDocumentWithConfig(v3Doc, &DrConfig{UseSchemaCache: true, DeterministicPaths: true})
	assert.Nil(t, walker.lineObjectPtrs)

	require.GreaterOrEqual(t, len(walker.Schemas), 2)
	first, second := walker.Schemas[0], walker.Schemas[1]
	walker.addLineObject(100000, first, nil)
	walker.addLineObject(100000, second, nil)
	walker.addLineObject(100000, first, nil)
	walker.addLineObject(100000, second, nil)
	assert.Len(t, walker.lineObjects[100000], 2)
}
