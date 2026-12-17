// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package changerator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/pb33f/doctor/model"
	"github.com/pb33f/libopenapi"
	wc "github.com/pb33f/libopenapi/what-changed/model"
	"github.com/pb33f/testify/require"
)

func TestComposedSchemaPlacement(t *testing.T) {
	if _, ok := any(new(wc.SchemaChanges)).(interface{ CompositionIndex() (int, bool) }); !ok {
		t.Skip("the pinned libopenapi release does not retain branch positions")
	}
	const spec = `{"openapi":"3.1.0","info":{"title":"Billing","version":"1"},"paths":{"/events":{"get":{"responses":{"200":{"description":"ok","content":{"application/json":{"schema":{"type":"string"}}}}}}},"/subscriptions":{"post":{"requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{"methods":{"anyOf":[%s]}}}}}},"responses":{"204":{"description":"ok"}}}}}}`
	const card = `{"type":"array","items":{"type":"string","enum":["card"]}}`
	const both = `{"type":"array","items":{"type":"string","enum":["card","bank"]}}`
	const other = `{"type":"string"}`
	for _, compact := range []bool{true, false} {
		build := func(branches string) *model.DrDocument {
			b := []byte(fmt.Sprintf(spec, branches))
			if !compact {
				var buf bytes.Buffer
				require.NoError(t, json.Indent(&buf, b, "", "  "))
				b = buf.Bytes()
			}
			d, err := libopenapi.NewDocument(b)
			require.NoError(t, err)
			t.Cleanup(d.Release)
			m, err := d.BuildV3Model()
			require.NoError(t, err)
			doc := model.NewDrDocumentAndGraph(m)
			t.Cleanup(doc.Release)
			return doc
		}
		for _, tc := range []struct {
			left, right string
			slot        int
		}{
			{both + "," + other, other + "," + card, 1},
			{other + "," + card, both + "," + other, 0},
		} {
			l, r := build(tc.left), build(tc.right)
			engine := NewChangerator(&ChangeratorConfig{LeftDrDoc: l.V3Document, RightDrDoc: r.V3Document, Doctor: r})
			report := engine.Changerate()
			require.NotNil(t, report)
			changes := report.GetAllChanges()
			require.Len(t, changes, 1)
			require.Equal(t, "enum", changes[0].Property)
			require.Equal(t, fmt.Sprintf("$.paths['/subscriptions'].post.requestBody.content['application/json'].schema.properties['methods'].anyOf[%d].items", tc.slot), changes[0].Path)
			require.Len(t, engine.DeduplicateChanges(), 1)
		}
	}
}
