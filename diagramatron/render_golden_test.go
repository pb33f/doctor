// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package diagramatron

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/pb33f/doctor/model"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/require"
)

var updateRenderGolden = flag.Bool("update-render", false, "rewrite testdata/render-golden.txt")

// renderGoldenSpecs are the specs whose Mermaid text the golden holds.
var renderGoldenSpecs = []string{
	"train-travel.yaml",
	"polymorphic-ecommerce.yaml",
	"polymorphic-notifications.yaml",
	"polymorphic-cms.yaml",
	"burgershop.openapi.yaml",
	"mermaid-fixture.yaml",
	"asana.yaml",
	"stripe.yaml",
}

// TestRender_GoldenUnchanged keeps the Mermaid text of every component schema
// in the fixture specs fixed. Both engines run: Mermaidify, as OpenAPI pages
// use it, and MermaidifySchema, as AsyncAPI pages use it. The golden holds a
// hash per schema, so a diff names the schema that moved.
//
// The hash is of the sorted lines. Mermaidify writes the properties of a
// flattened composition in map order, so line order is not stable today.
// Sorted lines still prove every line is byte-identical. The property limit
// is off for Mermaidify: with it on, map order also picks which properties
// make the cut.
func TestRender_GoldenUnchanged(t *testing.T) {
	var sb strings.Builder
	for _, spec := range renderGoldenSpecs {
		specBytes, err := os.ReadFile(filepath.Join("..", "test_specs", spec))
		require.NoError(t, err)
		doc, err := libopenapi.NewDocument(specBytes)
		require.NoError(t, err)
		v3Model, _ := doc.BuildV3Model()
		require.NotNil(t, v3Model)
		drDoc := model.NewDrDocument(v3Model)
		comps := drDoc.V3Document.Components
		if comps == nil || comps.Schemas == nil {
			continue
		}
		for pair := comps.Schemas.First(); pair != nil; pair = pair.Next() {
			name, sp := pair.Key(), pair.Value()
			unlimited := DefaultMermaidConfig()
			unlimited.MaxProperties = 0
			tardis := Mermaidify(context.Background(), sp, unlimited).Render()
			walker := MermaidifySchema(context.Background(), SchemaDiagramInput{
				Root: sp.Value,
				Identity: SchemaIdentity{
					CanonicalPath: "#/components/schemas/" + name,
					Name:          name,
				},
			}, DefaultMermaidConfig()).Render()
			fmt.Fprintf(&sb, "%s %s tardis %s\n", spec, name, renderHash(tardis))
			fmt.Fprintf(&sb, "%s %s walker %s\n", spec, name, renderHash(walker))
		}
	}
	golden := filepath.Join("testdata", "render-golden.txt")
	if *updateRenderGolden {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(sb.String()), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	require.Equal(t, string(want), sb.String(), "Render() output moved; Mermaid text must stay byte-identical")
}

func renderHash(s string) string {
	lines := strings.Split(s, "\n")
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:8])
}
