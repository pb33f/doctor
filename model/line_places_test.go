// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	dr "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel"
	"github.com/pb33f/testify/require"
)

// oneLineJSON writes a contract as JSON on one line, with its keys in the order they were in.
func oneLineJSON(t testing.TB, contract []byte) []byte {
	t.Helper()
	var root yaml.Node
	require.NoError(t, yaml.Unmarshal(contract, &root))
	var out bytes.Buffer
	text := func(value string) {
		quoted, err := json.Marshal(value)
		require.NoError(t, err)
		out.Write(quoted)
	}
	var write func(*yaml.Node)
	write = func(node *yaml.Node) {
		open, end := "{", "}"
		switch node.Kind {
		case yaml.DocumentNode:
			write(node.Content[0])
			return
		case yaml.AliasNode:
			write(node.Alias)
			return
		case yaml.SequenceNode:
			open, end = "[", "]"
		case yaml.ScalarNode:
			if node.Tag != "!!str" && json.Valid([]byte(node.Value)) {
				out.WriteString(node.Value)
			} else {
				text(node.Value)
			}
			return
		}
		out.WriteString(open)
		for i, child := range node.Content {
			switch {
			case node.Kind == yaml.MappingNode && i%2 == 1:
				out.WriteString(":")
			case i > 0:
				out.WriteString(",")
			}
			if node.Kind == yaml.MappingNode && i%2 == 0 {
				text(child.Value)
			} else {
				write(child)
			}
		}
		out.WriteString(end)
	}
	write(&root)
	return out.Bytes()
}

func manyLineJSON(t testing.TB, oneLine []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, json.Indent(&out, oneLine, "", " "))
	return out.Bytes()
}

func walkContract(t testing.TB, contract []byte) *DrDocument {
	t.Helper()
	document, err := libopenapi.NewDocument(contract)
	require.NoError(t, err)
	built, _ := document.BuildV3Model()
	require.NotNil(t, built)
	return NewDrDocumentWithConfig(built, &DrConfig{BuildGraph: true, UseSchemaCache: true, DeterministicPaths: true, SyncWalk: true})
}

func locatedPaths(models []dr.Foundational, err error) string {
	if err != nil {
		return "nothing"
	}
	paths := make([]string, len(models))
	for i, model := range models {
		paths[i] = model.GenerateJSONPath()
	}
	return strings.Join(paths, "\n")
}

func pathsInOrder[T dr.Foundational](models []T) []string {
	paths := make([]string, len(models))
	for i, model := range models {
		paths[i] = model.GenerateJSONPath()
	}
	return paths
}

// everyPlainValue has the lists and objects that belong to the model they are written in, not to one of their own.
const everyPlainValue = `
openapi: 3.1.0
info: {title: Plain values, version: 1.0.0, x-info: {owner: {team: core}}}
x-document: {tier: [gold, silver]}
jsonSchemaDialect: https://spec.openapis.org/oas/3.1/dialect/base
security: [{key: []}, {oauth: ['read', 'write']}]
servers:
  - {url: 'https://{region}.example.com', variables: {region: {default: eu, enum: [eu, us]}}}
tags: [{name: things, description: Things, x-tag: {order: 1}}]
paths:
  /things/{id}:
    parameters:
      - {name: id, in: path, required: true, schema: {type: string}, example: {a: [1, 2]}}
    get:
      tags: [things]
      operationId: getThing
      security: [{oauth: ['read']}]
      parameters:
        - {name: filter, in: query, content: {application/json: {schema: {type: object}, example: {deep: {deeper: [1]}}}}}
      responses:
        '200':
          description: ok
          headers:
            X-Rate: {schema: {type: integer}, example: {n: [1]}}
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Thing'}
              examples: {one: {summary: One, value: {id: a, tags: [b, {c: d}]}}}
          links:
            next: {operationId: getThing, parameters: {id: $response.body#/id}}
components:
  schemas:
    Thing:
      type: [object, 'null']
      required: [id, kind]
      default: {id: a, nested: {list: [1, 2]}}
      examples: [{id: a, tags: [x, y]}, {id: b}]
      dependentRequired: {id: [kind]}
      dependentSchemas: {id: {type: object, minProperties: 1}}
      patternProperties: {'^x-': {type: string}}
      $defs: {inner: {type: string, enum: [a, b]}}
      x-schema: {rows: [{a: 1}]}
      properties:
        id: {type: string, enum: [a, b], example: a}
        kind: {const: {a: [1]}, description: Kind}
        list: {type: array, prefixItems: [{type: string}, {type: integer}], items: {type: [string, 'null']}, example: [[1, 2], [3]]}
        choice:
          oneOf: [{$ref: '#/components/schemas/Cat'}, {type: object, properties: {name: {type: string}}, required: [name]}]
          discriminator: {propertyName: kind, mapping: {cat: '#/components/schemas/Cat'}}
        maybe: {if: {type: string}, then: {minLength: 1}, else: {type: number}, not: {type: boolean}, contentSchema: {type: object}}
    Cat: {type: object, additionalProperties: {type: string}, xml: {name: cat}, externalDocs: {url: 'https://example.com'}}
  securitySchemes:
    key: {type: apiKey, name: X-Key, in: header}
    oauth: {type: oauth2, flows: {clientCredentials: {tokenUrl: 'https://example.com', scopes: {read: Read, write: Write}}}}
`

// Everything in a contract is found at the same paths, whether it is written on one line or over many.
func TestOneLineContractIsLocatedLikeManyLines(t *testing.T) {
	for _, spec := range []string{
		"petstorev3.json", "burgershop.openapi.yaml", "train-travel.yaml", "polymorphic-cms.yaml", "polymorphic-ecommerce.yaml",
		"polymorphic-notifications.yaml", "inline-responses.openapi.yaml", "mermaid-fixture.yaml", "array_circle.yaml", "asana.yaml",
		"every plain value",
	} {
		t.Run(spec, func(t *testing.T) {
			contract := []byte(everyPlainValue)
			if spec != "every plain value" {
				var err error
				contract, err = os.ReadFile("../test_specs/" + spec)
				require.NoError(t, err)
			}
			line := oneLineJSON(t, contract)
			one, many := walkContract(t, line), walkContract(t, manyLineJSON(t, line))
			checked, different := 0, 0
			same := func(where, asked, a, b string) {
				checked++
				if a != b {
					if different++; different <= 5 {
						t.Errorf("%s, %s\non one line:\n%s\nover many:\n%s", where, asked, a, b)
					}
				}
			}
			var compare func(where string, a, b *yaml.Node)
			compare = func(where string, a, b *yaml.Node) {
				require.Len(t, a.Content, len(b.Content), where)
				same(where, "by node", locatedPaths(one.LocateModel(a)), locatedPaths(many.LocateModel(b)))
				if a.Kind != yaml.MappingNode {
					for i := range a.Content {
						compare(fmt.Sprintf("%s[%d]", where, i), a.Content[i], b.Content[i])
					}
					return
				}
				for i := 0; i < len(a.Content); i += 2 {
					key, member := a.Content[i], where+"."+a.Content[i].Value
					same(member, "by its key", locatedPaths(one.LocateModel(key)), locatedPaths(many.LocateModel(b.Content[i])))
					same(member, "by key and value", locatedPaths(one.LocateModelsByKeyAndValue(key, a.Content[i+1])),
						locatedPaths(many.LocateModelsByKeyAndValue(b.Content[i], b.Content[i+1])))
					compare(member, a.Content[i+1], b.Content[i+1])
				}
			}
			compare("$", one.index.GetRootNode().Content[0], many.index.GetRootNode().Content[0])
			require.Zero(t, different, "of %d", checked)
			require.Equal(t, pathsInOrder(many.Schemas), pathsInOrder(one.Schemas))
			require.Equal(t, pathsInOrder(many.Parameters), pathsInOrder(one.Parameters))
			require.Equal(t, pathsInOrder(many.Headers), pathsInOrder(one.Headers))
			require.Equal(t, pathsInOrder(many.MediaTypes), pathsInOrder(one.MediaTypes))
		})
	}
}

// Two files on one line each have their models at the same positions. A node is found only in its own file.
func TestOneLineFilesAreLocatedApart(t *testing.T) {
	const root = `{"openapi":"3.1.0","info":{"title":"Files","version":"1"},"paths":{` +
		`"/cat":{"get":{"responses":{"200":{"description":"ok","content":{"application/json":{"schema":{"$ref":"cat.json"}}}}}}},` +
		`"/dog":{"get":{"responses":{"200":{"description":"ok","content":{"application/json":{"schema":{"$ref":"dog.json"}}}}}}}}}`
	const animal = `{"type":"object","properties":{"name":{"type":"string","description":"%s"},"size":{"type":"object","properties":{"big":{"type":"boolean"}}}}}`

	walk := func(layout func(testing.TB, []byte) []byte) *DrDocument {
		dir := t.TempDir()
		for _, name := range []string{"cat", "dog"} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name+".json"), layout(t, fmt.Appendf(nil, animal, name)), 0o600))
		}
		document, err := libopenapi.NewDocumentWithConfiguration(layout(t, []byte(root)), &datamodel.DocumentConfiguration{
			BasePath: dir, AllowFileReferences: true,
		})
		require.NoError(t, err)
		built, err := document.BuildV3Model()
		require.NoError(t, err)
		return NewDrDocumentWithConfig(built, &DrConfig{BuildGraph: true, UseSchemaCache: true, DeterministicPaths: true, SyncWalk: true})
	}
	located := func(doc *DrDocument) map[string]string {
		found := make(map[string]string)
		for _, media := range doc.MediaTypes {
			for name, property := range media.SchemaProxy.Schema.PropertiesForRead().FromOldest() {
				schema := property.SchemaForRead()
				kind := schema.Value.GoLow().Type
				found[media.GenerateJSONPath()+" "+name] = locatedPaths(doc.LocateModelsByKeyAndValue(kind.KeyNode, kind.ValueNode))
			}
		}
		return found
	}
	one := located(walk(func(_ testing.TB, contract []byte) []byte { return contract }))
	require.Len(t, one, 4)
	for asked, paths := range one {
		require.NotContains(t, paths, "\n", asked)
		require.Equal(t, strings.Contains(asked, "/cat"), strings.Contains(paths, "/cat"), "%s: %s", asked, paths)
	}
	require.Equal(t, located(walk(manyLineJSON)), one)
}

// A document whose references were filled in can hold a node inside itself, or the same node very many times.
func TestOneLineLookupEndsWhenANodeHoldsItself(t *testing.T) {
	doc := walkContract(t, []byte(`{"openapi":"3.1.0","info":{"title":"Loop","version":"1"},"paths":{},"components":{"schemas":{`+
		`"Loop":{"type":"object","example":{"again":{}},"properties":{"again":{"type":"object","example":{"again":{}}}}}}}}`))
	member := func(node *yaml.Node, path ...string) *yaml.Node {
		for _, name := range path {
			at := slices.IndexFunc(node.Content, func(key *yaml.Node) bool { return key.Value == name })
			require.GreaterOrEqual(t, at, 0, name)
			node = node.Content[at+1]
		}
		return node
	}
	loop := member(doc.index.GetRootNode().Content[0], "components", "schemas", "Loop")
	properties, example := member(loop, "properties"), member(loop, "example")
	properties.Content[1] = loop
	example.Content[1] = example

	// 2 to the power of 64 ways to the last node
	shared := &yaml.Node{Kind: yaml.ScalarNode, Line: 1, Column: 9000}
	for range 64 {
		shared = &yaml.Node{Kind: yaml.SequenceNode, Line: 1, Column: 9000, Content: []*yaml.Node{shared, shared}}
	}
	example.Content = append(example.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "shared", Line: 1, Column: 8999}, shared)

	done := make(chan string, 1)
	go func() {
		doc.finishLineIndex()
		done <- locatedPaths(doc.LocateModel(loop))
	}()
	select {
	case found := <-done:
		require.Contains(t, found, "$.components.schemas['Loop']")
	case <-time.After(10 * time.Second):
		t.Fatal("the lookup did not end")
	}
}

// Looking a contract on one line up must not get slower with everything else that is in it.
func BenchmarkLocateOnOneLine(b *testing.B) {
	for _, size := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			var contract bytes.Buffer
			contract.WriteString(`{"openapi":"3.1.0","info":{"title":"One line","version":"1"},"paths":{},"components":{"schemas":{`)
			for i := range size {
				if i > 0 {
					contract.WriteByte(',')
				}
				fmt.Fprintf(&contract, `"S%d":{"type":"object","properties":{"id":{"type":"string"}}}`, i)
			}
			contract.WriteString("}}}")
			doc := walkContract(b, contract.Bytes())
			schema := doc.Schemas[len(doc.Schemas)/2]
			// the first lookup arranges the line, once
			_, err := doc.LocateModelsByKeyAndValue(schema.GetKeyNode(), schema.GetValueNode())
			require.NoError(b, err)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := doc.LocateModelsByKeyAndValue(schema.GetKeyNode(), schema.GetValueNode()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
