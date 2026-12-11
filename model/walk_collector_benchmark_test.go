// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"testing"

	"github.com/pb33f/libopenapi"
	highV3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// The collector's buffers are paid for on every walk, so the benchmark covers a minimal walk as well as large ones,
// with and without the graph.
func BenchmarkWalkerCollectorBuffers(b *testing.B) {
	minimal, err := libopenapi.NewDocument([]byte("openapi: 3.1.0\ninfo:\n  title: minimal\n  version: 1.0.0\n" +
		"paths:\n  /a:\n    get:\n      responses:\n        '200':\n          description: ok\n" +
		"          content:\n            application/json:\n              schema:\n                type: string\n"))
	if err != nil {
		b.Fatal(err)
	}
	minimalModel, buildErr := minimal.BuildV3Model()
	if buildErr != nil {
		b.Fatal(buildErr)
	}
	large := loadWalkBenchmarkDocument(b, "../test_specs/stripe.yaml", false)

	for _, bm := range []struct {
		name   string
		doc    *libopenapi.DocumentModel[highV3.Document]
		config *DrConfig
	}{
		{"minimal", minimalModel, &DrConfig{UseSchemaCache: true}},
		{"large", large, &DrConfig{UseSchemaCache: true}},
		{"large_graph", large, &DrConfig{UseSchemaCache: true, BuildGraph: true}},
	} {
		b.Run(bm.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				walker := newDrDocumentWithWalkOptions(b, bm.doc, bm.config, walkOptions{})
				if len(walker.Schemas) == 0 {
					b.Fatal("expected schemas")
				}
				walker.Release()
			}
		})
	}
}
