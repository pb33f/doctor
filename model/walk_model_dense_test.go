// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"fmt"
	"testing"

	dr "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/testify/require"
)

func TestSingleLineModelOwnership(t *testing.T) {
	for _, size := range []int{2, denseLineSize, denseLineSize + 1, 2048} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			doc := new(DrDocument)
			var last *lineIndexObject
			calls := 0
			for i := range size {
				key := &yaml.Node{Line: 1, Column: 10*i + 1}
				value := &yaml.Node{Line: 1, Column: 10*i + 5}
				last = &lineIndexObject{
					Foundation: &dr.Foundation{KeyNode: key, ValueNode: value},
					path:       fmt.Sprintf("$.properties['item%d']", i), calls: &calls,
				}
				doc.addLineObject(1, last, nil)
			}
			alias := *last
			doc.addLineObject(1, &alias, nil)
			doc.addLineObject(1, &alias, nil)
			// Allow the initial small bucket scan but bound the remaining path work.
			require.Less(t, calls, denseLineSize*denseLineSize+2*size)
			doc.finishLineIndex()
			require.Nil(t, doc.linePaths)
			require.Len(t, doc.lineObjects[1], size)
			if size > denseLineSize {
				require.NotNil(t, doc.denseOwners[1])
			}
			for _, node := range []*yaml.Node{last.KeyNode, last.ValueNode} {
				owners := doc.ModelsForNode(node)
				require.Len(t, owners, 1)
				require.Same(t, last, owners[0])
				owners[0] = nil
				require.Same(t, last, doc.ModelsForNode(node)[0])
				otherFile := *node
				require.Empty(t, doc.ModelsForNode(&otherFile))
			}
			all, err := doc.LocateModelByLine(1)
			require.NoError(t, err)
			require.Len(t, all, size)
			doc.Release()
			require.Nil(t, doc.denseOwners)
			require.Empty(t, doc.ModelsForNode(last.KeyNode))
		})
	}
}

func TestSharedNodeOwners(t *testing.T) {
	var doc DrDocument
	shared := &yaml.Node{Line: 1}
	for i := range denseLineSize + 1 {
		node := &yaml.Node{Line: 1}
		if i < 2 {
			node = shared
		}
		doc.addLineObject(1, &lineIndexObject{Foundation: &dr.Foundation{KeyNode: node, ValueNode: node}, path: fmt.Sprint(i)}, nil)
	}
	doc.finishLineIndex()
	require.Len(t, doc.ModelsForNode(shared), 2)
	require.Empty(t, doc.ModelsForNode(nil))
	require.Empty(t, doc.ModelsForNode(&yaml.Node{}))
	require.Empty(t, (*DrDocument)(nil).ModelsForNode(shared))
}
