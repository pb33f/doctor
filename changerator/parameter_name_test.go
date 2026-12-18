// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package changerator

import (
	"os"
	"strings"
	"testing"

	drModel "github.com/pb33f/doctor/model"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func TestParameterNames_PopulatedAfterChangerate(t *testing.T) {
	leftBytes, err := os.ReadFile("../test_specs/petstorev3-original.json")
	require.NoError(t, err)
	rightBytes, err := os.ReadFile("../test_specs/petstorev3-openapi-changes.json")
	require.NoError(t, err)

	leftDoc, err := libopenapi.NewDocument(leftBytes)
	require.NoError(t, err)
	leftModel, err := leftDoc.BuildV3Model()
	require.NoError(t, err)
	leftDrDoc := drModel.NewDrDocumentAndGraph(leftModel)
	t.Cleanup(leftDrDoc.Release)

	rightDoc, err := libopenapi.NewDocument(rightBytes)
	require.NoError(t, err)
	rightModel, err := rightDoc.BuildV3Model()
	require.NoError(t, err)
	rightDrDoc := drModel.NewDrDocumentAndGraph(rightModel)
	t.Cleanup(rightDrDoc.Release)

	cr := NewChangerator(&ChangeratorConfig{
		LeftDrDoc:  leftDrDoc.V3Document,
		RightDrDoc: rightDrDoc.V3Document,
		Doctor:     rightDrDoc,
	})
	cr.Changerate()

	require.NotNil(t, cr.ParameterNames, "ParameterNames should be populated after Changerate")
	assert.NotEmpty(t, cr.ParameterNames, "ParameterNames should contain entries for petstore parameters")
}

func TestResolveParameterName_ReturnsName(t *testing.T) {
	leftBytes, err := os.ReadFile("../test_specs/petstorev3-original.json")
	require.NoError(t, err)
	rightBytes, err := os.ReadFile("../test_specs/petstorev3-openapi-changes.json")
	require.NoError(t, err)

	leftDoc, err := libopenapi.NewDocument(leftBytes)
	require.NoError(t, err)
	leftModel, err := leftDoc.BuildV3Model()
	require.NoError(t, err)
	leftDrDoc := drModel.NewDrDocumentAndGraph(leftModel)
	t.Cleanup(leftDrDoc.Release)

	rightDoc, err := libopenapi.NewDocument(rightBytes)
	require.NoError(t, err)
	rightModel, err := rightDoc.BuildV3Model()
	require.NoError(t, err)
	rightDrDoc := drModel.NewDrDocumentAndGraph(rightModel)
	t.Cleanup(rightDrDoc.Release)

	cr := NewChangerator(&ChangeratorConfig{
		LeftDrDoc:  leftDrDoc.V3Document,
		RightDrDoc: rightDrDoc.V3Document,
		Doctor:     rightDrDoc,
	})
	cr.Changerate()

	// petstore has parameters — verify at least one resolves
	found := false
	for path, name := range cr.ParameterNames {
		assert.NotEmpty(t, name, "parameter name should not be empty for path %s", path)
		resolved := cr.ResolveParameterName(path)
		assert.Equal(t, name, resolved)
		found = true
	}
	assert.True(t, found, "should have found at least one parameter name")
}

func TestResolveParameterName_UnknownPath(t *testing.T) {
	cr := &Changerator{}
	assert.Equal(t, "", cr.ResolveParameterName("$.nonexistent.parameters[0]"))
}

func TestPathItemParametersKeepTheirOwners(t *testing.T) {
	const before = `{"openapi":"3.1.0","info":{"title":"ledger","version":"1"},"paths":{"/ledger":{"parameters":[{"name":"amount","in":"query","schema":{"type":"integer","maximum":10}},{"name":"tax","in":"query","schema":{"type":"integer","maximum":10}}],"post":{"responses":{"204":{"description":"OK"}}}}}}`
	const after = `{"openapi":"3.1.0","info":{"title":"ledger","version":"1"},"paths":{"/ledger":{"parameters":[{"name":"tax","in":"query","schema":{"type":"integer","maximum":9}},{"name":"amount","in":"query","schema":{"type":"integer","maximum":9}}],"post":{"responses":{"204":{"description":"OK"}}}}}}`
	for _, pretty := range []bool{false, true} {
		layout := func(input string) string {
			if pretty {
				return strings.ReplaceAll(input, ",", ",\n")
			}
			return input
		}
		c, changes := buildComparisonGraph(t, layout(before), layout(after))
		rows := changes.GetAllChanges()
		require.Len(t, rows, 2)
		var paths []string
		for _, row := range rows {
			require.True(t, row.Breaking)
			paths = append(paths, row.Path)
			uses := row.GetUses()
			require.Len(t, uses, 1)
			owner := strings.TrimSuffix(row.Path, ".schema")
			name := c.ResolveParameterName(owner)
			require.NotEmpty(t, name)
			require.Contains(t, uses[0].Identity, "query="+name)
		}
		require.ElementsMatch(t, []string{"$.paths['/ledger'].parameters[0].schema", "$.paths['/ledger'].parameters[1].schema"}, paths)
		require.Equal(t, "tax", c.ResolveParameterName("$.paths['/ledger'].parameters[0]"))
		require.Equal(t, "amount", c.ResolveParameterName("$.paths['/ledger'].parameters[1]"))
	}
}

func TestPathItemParameterDescriptionStaysOnParameter(t *testing.T) {
	const before = `openapi: 3.1.0
info: {title: ledger, version: '1'}
paths:
  /ledger:
    parameters:
      - {name: amount, in: query, description: original, schema: {type: integer}}
    get:
      responses:
        '200': {description: OK}`
	_, changes := buildComparisonGraph(t, before, strings.Replace(before, "original", "new", 1))
	rows := changes.GetAllChanges()
	require.Len(t, rows, 1)
	require.Equal(t, "$.paths['/ledger'].parameters[0]", rows[0].Path)
	require.False(t, rows[0].Breaking)
}

func TestSameNameParameterOwnership(t *testing.T) {
	const before = `openapi: 3.1.0
info: {title: ledger, version: '1'}
paths:
  /ledger:
    get:
      parameters:
        - {in: query, name: amount, schema: {type: integer, maximum: 10}}
        - {in: header, name: amount, description: original, schema: {type: integer, maximum: 11}}
      responses:
        '200': {description: OK}`
	const path = "$.paths['/ledger'].get.parameters"
	for _, tc := range []struct{ old, new, owner string }{
		{"maximum: 10", "maximum: 8", "[0].schema"},
		{"maximum: 11", "maximum: 9", "[1].schema"},
		{", maximum: 11", "", "[1].schema"},
		{"original", "revised", "[1]"},
		{"description: original, ", "", "[1]"},
	} {
		_, changes := buildComparisonGraph(t, before, strings.Replace(before, tc.old, tc.new, 1))
		rows := changes.GetAllChanges()
		require.Len(t, rows, 1)
		require.Equal(t, path+tc.owner, rows[0].Path)
	}
	both := strings.Replace(before, "in: query,", "in: query, description: original,", 1)
	c, annotations := buildComparisonGraph(t, both, strings.ReplaceAll(both, "original", "new"))
	require.Len(t, annotations.GetAllChanges(), 2)
	require.Equal(t, "query=amount", c.ResolveParameterName(path+"[0]"))
	require.Equal(t, "header=amount", c.ResolveParameterName(path+"[1]"))
	withLiteral := strings.Replace(both, "      responses:", "        - {in: query, name: 'header=amount', description: original, schema: {type: string}}\n      responses:", 1)
	c, _ = buildComparisonGraph(t, withLiteral, strings.ReplaceAll(withLiteral, "original", "new"))
	require.Equal(t, "query=header=amount", c.ResolveParameterName(path+"[2]"))

	_, changes := buildComparisonGraph(t, before, strings.NewReplacer("maximum: 10", "maximum: 8", "maximum: 11", "maximum: 9").Replace(before))
	rows := changes.GetAllChanges()
	require.Len(t, rows, 2)
	for _, row := range rows {
		require.Equal(t, map[string]string{"8": path + "[0].schema", "9": path + "[1].schema"}[row.New], row.Path)
	}
}

func TestRemovalFromSecondSameNameParameter(t *testing.T) {
	const spec = `openapi: 3.1.0
info: {title: Ledger, version: '1'}
paths:
  /ledger:
    post:
      parameters:
        - {in: query, name: amount, schema: {type: string}}
        - {in: header, name: amount, schema: {type: string, description: units}, x-tier: beta}
      responses: {'204': {description: saved}}
`
	for _, field := range []string{", description: units", ", x-tier: beta"} {
		_, changes := buildComparisonGraph(t, spec, strings.Replace(spec, field, "", 1))
		require.Len(t, changes.GetAllChanges(), 1)
		require.Contains(t, changes.GetAllChanges()[0].Path, ".parameters[1]")
	}
}
