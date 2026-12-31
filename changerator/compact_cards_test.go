// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package changerator

import (
	"bytes"
	"os"
	"testing"

	"github.com/pb33f/doctor/model"
	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// A change sizes its node again. A graph sized for compact cards stays
// compact: the changed card keeps its width and gains the one row a change is
// given. A classic graph is sized as it always was.
func TestChangerate_KeepsCompactCardSizes(t *testing.T) {
	left, err := os.ReadFile("../test_specs/train-travel.yaml")
	require.NoError(t, err)
	before, after := []byte("summary: Get a list of train stations"), []byte("summary: List the train stations")
	require.True(t, bytes.Contains(left, before))
	right := bytes.Replace(left, before, after, 1)

	const operation = "$.paths['/stations'].get"
	for _, tt := range []struct {
		name          string
		compact       bool
		width, height int
	}{
		{"compact", true, 144, 175},
		{"classic", false, 216, 175},
	} {
		t.Run(tt.name, func(t *testing.T) {
			walk := func(spec []byte) *model.DrDocument {
				doc, err := libopenapi.NewDocument(spec)
				require.NoError(t, err)
				built, errs := doc.BuildV3Model()
				require.Empty(t, errs)
				return model.NewDrDocumentWithConfig(built, &model.DrConfig{
					BuildGraph: true, RenderChanges: true, UseSchemaCache: true, CompactCards: tt.compact,
				})
			}
			leftDoc, rightDoc := walk(left), walk(right)

			find := func() *v3.Node {
				for _, node := range rightDoc.Nodes {
					if node.Id == operation {
						return node
					}
				}
				return nil
			}
			node := find()
			require.NotNil(t, node)
			assert.Equal(t, tt.width, node.Width)
			assert.Equal(t, tt.height-v3.HEIGHT, node.Height)

			cd := NewChangerator(&ChangeratorConfig{
				LeftDrDoc: leftDoc.V3Document, RightDrDoc: rightDoc.V3Document, Doctor: rightDoc,
			})
			require.NotNil(t, cd.Changerate())

			require.NotEmpty(t, node.Changes, "the operation's summary changed")
			assert.Equal(t, tt.width, node.Width)
			assert.Equal(t, tt.height, node.Height, "one more row for the change")
		})
	}
}
