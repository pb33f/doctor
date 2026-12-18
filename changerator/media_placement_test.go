// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package changerator

import (
	"strings"
	"testing"

	"github.com/pb33f/doctor/model"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/require"
)

const mediaPlacementSpec = `openapi: 3.2.0
info: {title: Delivery, version: "1"}
paths:
  /delivery:
    post:
      requestBody:
        content:
          multipart/form-data:
            schema: {type: object, properties: {note: {type: string}}}
            encoding:
              note: {contentType: text/plain}
      responses:
        '200':
          description: accepted
          content:
            application/x-ndjson:
              itemSchema: {type: string, enum: [new]}
            multipart/mixed:
              schema: {type: array, prefixItems: [{type: object}, {type: string}], items: {type: string}}
              prefixEncoding: [{}, {contentType: text/plain}]
              itemEncoding: {contentType: text/plain}
`

func TestMediaChangePlacement(t *testing.T) {
	const spec = mediaPlacementSpec
	build := func(source string) *model.DrDocument {
		d, err := libopenapi.NewDocument([]byte(source))
		require.NoError(t, err)
		t.Cleanup(d.Release)
		m, err := d.BuildV3Model()
		require.NoError(t, err)
		doc := model.NewDrDocumentAndGraph(m)
		t.Cleanup(doc.Release)
		return doc
	}
	changed := strings.ReplaceAll(strings.Replace(spec, "[new]", "[new, ready]", 1), "text/plain", "text/*")
	const operation = "$.paths['/delivery'].post."
	const output = operation + "responses['200'].content"
	all := []string{
		operation + "requestBody.content['multipart/form-data'].encoding['note']",
		output + "['application/x-ndjson'].itemSchema",
		output + "['multipart/mixed'].prefixEncoding[1]",
		output + "['multipart/mixed'].itemEncoding",
	}
	removed := strings.Replace(spec, "prefixEncoding: [{}, {contentType: text/plain}]", "prefixEncoding: []", 1)
	positions := []string{output + "['multipart/mixed'].prefixEncoding[0]", all[2]}
	for _, tc := range []struct {
		a, b string
		want []string
	}{
		{spec, changed, all}, {changed, spec, all}, {spec, removed, positions}, {removed, spec, positions},
		{spec, strings.Replace(spec, "itemEncoding: {", "itemEncoding: {x-name: stream, ", 1), []string{all[3]}},
	} {
		a, b := tc.a, tc.b
		l, r := build(a), build(b)
		engine := NewChangerator(&ChangeratorConfig{LeftDrDoc: l.V3Document, RightDrDoc: r.V3Document, Doctor: r})
		report := engine.Changerate()
		require.NotNil(t, report)
		var paths []string
		for _, ch := range report.GetAllChanges() {
			paths = append(paths, ch.Path)
			require.NotNil(t, ch.Context)
		}
		require.ElementsMatch(t, tc.want, paths)
		require.Len(t, engine.DeduplicateChanges(), len(tc.want))
		root := r.V3Document.Node
		engine.BuildNodeChangeTree(root)
		engine.PrepareChangeViewGraph(root)
		require.Equal(t, len(tc.want), root.SubtreeChanges.Total)
	}
}
