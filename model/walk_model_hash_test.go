// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"testing"

	drV3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/index"
	"github.com/pb33f/testify/require"
)

func TestDifferentHashPrefix(t *testing.T) {
	a := &yaml.Node{Tag: "!!str", Line: 1, Column: 23, Value: "4"}
	for _, tt := range []struct {
		name   string
		b      *yaml.Node
		reject bool
	}{
		{"nil", nil, false},
		{"same root different value", &yaml.Node{Tag: "!!str", Line: 1, Column: 23, Value: "5"}, false},
		{"different tag", &yaml.Node{Tag: "!!int", Line: 1, Column: 23, Value: "4"}, true},
		{"different line", &yaml.Node{Tag: "!!str", Line: 9, Column: 23, Value: "4"}, true},
		{"different column", &yaml.Node{Tag: "!!str", Line: 1, Column: 22, Value: "4"}, true},
		{"negative coordinate", &yaml.Node{Tag: "!!str", Line: -1, Column: 23}, false},
		{"same digits", &yaml.Node{Tag: "!!str", Line: 12, Column: 3, Value: "4"}, false},
		{"shorter coordinate prefix", &yaml.Node{Tag: "!!str", Line: 1, Column: 2, Value: "34"}, false},
		{"longer tag prefix", &yaml.Node{Tag: "!!str1", Line: 2, Column: 3, Value: "4"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.reject, differentHashPrefix(a, tt.b))
			require.Equal(t, tt.reject, differentHashPrefix(tt.b, a))
			if tt.reject {
				require.NotEqual(t, index.HashNode(a), index.HashNode(tt.b))
			}
		})
	}
}

func TestHashPrefixRetainsMatchingSubtrees(t *testing.T) {
	child := &yaml.Node{Tag: "!!str", Value: "child"}
	a := &yaml.Node{Tag: "!!seq", Line: 1, Column: 23, Content: []*yaml.Node{child}}
	b := &yaml.Node{Tag: "!!seq", Line: 12, Column: 3, Content: []*yaml.Node{child}}
	require.Equal(t, index.HashNode(a), index.HashNode(b))
	require.False(t, differentHashPrefix(a, b))
}

func BenchmarkDifferentHashPrefix(b *testing.B) {
	a := &yaml.Node{Tag: "!!map", Line: 1432, Column: 9}
	other := &yaml.Node{Tag: "!!map", Line: 1432, Column: 11}
	b.ReportAllocs()
	for b.Loop() {
		if !differentHashPrefix(a, other) {
			b.Fatal("mismatched prefixes")
		}
	}
}

type lookupRoot struct{ node *yaml.Node }

func (r lookupRoot) GetRootNode() *yaml.Node { return r.node }

func TestLocateModelsByKeyAndValueHashFallback(t *testing.T) {
	// force origin lookup with a model whose low-level root has no index
	var root, external yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte("schema: local\n"), &root))
	require.NoError(t, yaml.Unmarshal([]byte("other:\n  schema: remote\n"), &external))
	cfg := index.CreateOpenAPIIndexConfig()
	cfg.SpecAbsolutePath = "root.yaml"
	rolo := index.NewRolodex(cfg)
	idx := index.NewSpecIndexWithConfig(&root, cfg)
	idx.SetRolodex(rolo)
	rolo.SetRootIndex(idx)
	ext := index.CreateOpenAPIIndexConfig()
	ext.SpecAbsolutePath = "other.yaml"
	rolo.AddIndex(index.NewSpecIndexWithConfig(&external, ext))

	key := root.Content[0].Content[0]
	for _, tc := range []struct {
		name  string
		value *yaml.Node
	}{
		{"local", root.Content[0].Content[1]},
		{"external", external.Content[0].Content[1].Content[1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := tc.value
			clone, wrongPosition, wrongContent := *value, *value, *value
			wrongPosition.Column++
			wrongContent.Value = "unrelated"
			modelFor := func(n *yaml.Node) *nodeMapObject {
				obj := &nodeMapObject{value: lookupRoot{n}}
				obj.Parent = &drV3.Foundation{KeyNode: key}
				return obj
			}
			for _, rootNode := range []*yaml.Node{value, &clone} {
				match := modelFor(rootNode)
				candidates := []any{modelFor(&wrongPosition), modelFor(&wrongContent), match}
				walker := &DrDocument{index: idx, lineObjects: map[int][]any{key.Line: candidates}}
				walker.lineObjects[value.Line] = candidates
				models, err := walker.LocateModelsByKeyAndValue(key, value)
				require.NoError(t, err)
				require.Len(t, models, 1)
				require.Same(t, match, models[0])
			}
		})
	}
}
