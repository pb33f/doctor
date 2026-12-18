// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"fmt"
	"testing"

	dr "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/low"
	"github.com/pb33f/testify/require"
)

type graphAlias struct{ ref *low.Reference }

func (a graphAlias) GoLowUntyped() any { return a.ref }

func TestGraphTargetsKeepFirstOwner(t *testing.T) {
	target, other, missing := &yaml.Node{Line: 7}, &yaml.Node{Line: 7}, &yaml.Node{Line: 7}
	ref := new(low.Reference)
	ref.SetReference("#/components/schemas/Record", target)
	alias := &dr.Node{Id: "alias", Value: target, ValueLine: 7}
	alias.SetInstance(graphAlias{ref})
	sameLine := &dr.Node{Id: "same-line", Value: other, ValueLine: 7}
	owner := &dr.Node{Id: "owner", Value: target, ValueLine: 7}
	duplicate := &dr.Node{Id: "duplicate", Value: target, ValueLine: 7}
	unused := &dr.Node{Id: "unused", Value: &yaml.Node{Line: 12}, ValueLine: 12}
	nodes := []*dr.Node{alias, sameLine, owner, duplicate, unused}
	refs := []*dr.Edge{
		{TargetLine: 7, TargetNode: target},
		{TargetLine: 7, TargetNode: missing},
		{TargetLine: 7},
		{Targets: []string{"unused"}},
	}
	ids, values, lines := indexGraphTargets(nodes, refs)
	require.Len(t, ids, len(nodes))
	require.Same(t, unused, ids[unused.Id])
	require.Len(t, values, 2)
	require.Same(t, owner, values[target])
	require.Nil(t, values[missing])
	require.Len(t, lines, 1)
	require.Same(t, sameLine, lines[7])
	_, values, lines = indexGraphTargets(nodes, nil)
	require.Empty(t, values)
	require.Empty(t, lines)
}

func TestGraphChildrenKeepOrderAcrossPromotion(t *testing.T) {
	parent := &dr.Node{Id: "parent", Children: []*dr.Node{nil}}
	sets := make(map[string]map[string]struct{})
	for i := range 18 {
		id := fmt.Sprint(i)
		first := &dr.Node{Id: id}
		appendGraphChild(parent, first, sets)
		appendGraphChild(parent, &dr.Node{Id: id}, sets)
		require.Len(t, parent.Children, i+2)
		require.Same(t, first, parent.Children[i+1])
	}
	appendGraphChild(parent, &dr.Node{Id: "0"}, sets)
	require.Len(t, parent.Children, 19)
}
