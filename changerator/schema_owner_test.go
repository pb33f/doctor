// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package changerator

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pb33f/doctor/changerator/renderer"
	"github.com/pb33f/doctor/model"
	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel"
	"github.com/pb33f/testify/require"
)

func TestSchemaOwnersRequireUniqueMapping(t *testing.T) {
	one := &yaml.Node{Line: 1, Column: 1}
	other := &yaml.Node{Line: 1, Column: 1}
	a := &v3.Node{DrInstance: &v3.Schema{}, Value: one}
	b := &v3.Node{DrInstance: &v3.Schema{}, Value: other}
	nonSchema := &v3.Node{DrInstance: &v3.Parameter{}, Value: one}
	owners := schemaOwners([]*v3.Node{a, b, nonSchema, a})
	require.Same(t, a, owners[one])
	require.Same(t, b, owners[other])
	alias := &v3.Node{DrInstance: &v3.Schema{}, Value: one}
	owners = schemaOwners([]*v3.Node{a, b, alias, a})
	require.Nil(t, owners[one])
	require.Same(t, b, owners[other])
}

// An edit in the file of an external schema belongs to the node that stands for the
// schema in the graph. The graph has one such node, where the schema is first used.
func TestExternalSchemaEditsGoToTheirNode(t *testing.T) {
	const head = "openapi: 3.1.0\ninfo: {title: Stock, version: '1'}\n"
	const operation = "paths:\n  /items:\n    get:\n      responses:\n        '200':\n          description: ok\n          content:\n            application/json:\n              schema: {$ref: '%s'}\n"
	const usage = "$.paths['/items'].get.responses['200'].content['application/json'].schema"
	path := func(ref string) string { return strings.Replace(operation, "%s", ref, 1) }
	again := func(ref string) string {
		return strings.Replace(strings.TrimPrefix(path(ref), "paths:\n"), "/items", "/more", 1)
	}
	for name, test := range map[string]struct{ spec, owner string }{
		"component":               {head + "paths: {}\ncomponents: {schemas: {Item: {$ref: ./item.yaml}}}\n", "$.components.schemas['Item']"},
		"component through files": {head + "paths: {}\ncomponents: {schemas: {Item: {$ref: ./link.yaml}}}\n", "$.components.schemas['Item']"},
		"component used once":     {head + path("#/components/schemas/Item") + "components: {schemas: {Item: {$ref: ./item.yaml}}}\n", usage},
		"component used twice":    {head + path("#/components/schemas/Item") + again("#/components/schemas/Item") + "components: {schemas: {Item: {$ref: ./item.yaml}}}\n", usage},
		"two operations":          {head + path("./item.yaml") + again("./item.yaml"), usage},
		"operation":               {head + path("./item.yaml"), usage},
		"operation and component": {head + path("./item.yaml") + "components: {schemas: {Item: {$ref: ./item.yaml}}}\n", usage},
		"two components":          {head + "paths: {}\ncomponents: {schemas: {Item: {$ref: ./item.yaml}, Same: {$ref: ./item.yaml}}}\n", "root"},
	} {
		t.Run(name, func(t *testing.T) {
			build := func(kind string) *model.DrDocument {
				cfg := datamodel.NewDocumentConfiguration()
				cfg.BasePath = t.TempDir()
				cfg.SpecFilePath = filepath.Join(cfg.BasePath, "api.yaml")
				cfg.AllowFileReferences = true
				require.NoError(t, os.WriteFile(filepath.Join(cfg.BasePath, "item.yaml"), []byte("type: "+kind+"\n"), 0600))
				require.NoError(t, os.WriteFile(filepath.Join(cfg.BasePath, "link.yaml"), []byte("$ref: ./item.yaml\n"), 0600))
				d, err := libopenapi.NewDocumentWithConfiguration([]byte(test.spec), cfg)
				require.NoError(t, err)
				t.Cleanup(d.Release)
				m, err := d.BuildV3Model()
				require.NoError(t, err)
				doc := model.NewDrDocumentAndGraph(m)
				t.Cleanup(doc.Release)
				return doc
			}
			l, r := build("string"), build("integer")
			engine := NewChangerator(&ChangeratorConfig{LeftDrDoc: l.V3Document, RightDrDoc: r.V3Document, Doctor: r})
			require.NotNil(t, engine.Changerate())
			require.Len(t, engine.Changes, 1)
			var owners []string
			for _, node := range append([]*v3.Node{r.V3Document.Node}, r.Nodes...) {
				for _, changed := range node.GetChanges() {
					if slices.Contains(changed.GetPropertyChanges(), engine.Changes[0]) && !slices.Contains(owners, node.Id) {
						owners = append(owners, node.Id)
					}
				}
			}
			require.Equal(t, []string{test.owner}, owners)

			// The report names the file that was edited and lists the edit once.
			report := engine.GenerateMarkdownReport()
			require.Contains(t, report, "| Schema | 1 | 1 |")
			require.Regexp(t, "### Referenced Files\n\n---\n\n#### Schema: `(\\./)?item\\.yaml` ", report)
			require.Equal(t, 1, strings.Count(report, "type ` changed to *'integer'*"))

			// The tree says which file the position is in.
			for _, node := range engine.ChangedNodes {
				if node.Id == "root" {
					engine.BuildNodeChangeTree(node)
					break
				}
			}
			require.Regexp(t, `type \[(\./)?item\.yaml\] \(1:7\)`, renderer.NewTreeRenderer(r.V3Document.Node, nil).Render())
		})
	}
}
