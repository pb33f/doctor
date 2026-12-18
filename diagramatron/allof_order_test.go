// Copyright 2023-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package diagramatron

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/pb33f/doctor/model"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// allOfOrderSpec has a schema whose properties come from two inline allOf
// members: p01 to p30 in the first, and a second definition of p05 in the
// second. With the default limit of 20, the class must show p01 to p20 in
// that order, with p05 in its first place and its second definition.
func allOfOrderSpec() string {
	var props strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&props, "            p%02d:\n              type: string\n", i)
	}
	return `openapi: 3.1.0
info:
  title: order
  version: 1.0.0
paths: {}
components:
  schemas:
    Big:
      type: object
      allOf:
        - type: object
          properties:
` + props.String() + `        - type: object
          properties:
            p05:
              type: integer
`
}

func TestFlattenAllOf_KeepsDeclarationOrderUnderTheLimit(t *testing.T) {
	doc, err := libopenapi.NewDocument([]byte(allOfOrderSpec()))
	require.NoError(t, err)
	v3Model, errs := doc.BuildV3Model()
	require.Empty(t, errs)
	drDoc := model.NewDrDocument(v3Model)
	schema := drDoc.V3Document.Components.Schemas.GetOrZero("Big")
	require.NotNil(t, schema)

	// Go randomises map order on every range, so a map-ordered class
	// shows up within a few runs.
	var first string
	for run := 0; run < 25; run++ {
		diagram := Mermaidify(context.Background(), schema, DefaultMermaidConfig())
		out := diagram.Render()
		if run == 0 {
			first = out
			continue
		}
		require.Equal(t, first, out, "Render must be the same on every run")
	}

	var names []string
	for _, line := range strings.Split(first, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.HasPrefix(fields[1], "p") {
			names = append(names, fields[1])
		}
	}
	want := make([]string, 0, 20)
	for i := 1; i <= 20; i++ {
		want = append(want, fmt.Sprintf("p%02d", i))
	}
	assert.Equal(t, want, names, "the first 20 properties, in declaration order")
	assert.Contains(t, first, "+integer? p05", "the later definition of p05 wins, in p05's first place")
}
