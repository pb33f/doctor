// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"os"
	"testing"

	drV3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func walkTrainTravelGraph(t *testing.T, compact bool) *DrDocument {
	t.Helper()
	spec, err := os.ReadFile("../test_specs/train-travel.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(spec)
	require.NoError(t, err)

	v3Doc, errs := doc.BuildV3Model()
	require.Empty(t, errs)

	drDoc := NewDrDocumentWithConfig(v3Doc, &DrConfig{
		BuildGraph:     true,
		UseSchemaCache: true,
		CompactCards:   compact,
	})
	require.NotNil(t, drDoc)
	return drDoc
}

func nodesById(drDoc *DrDocument) map[string]*drV3.Node {
	byId := make(map[string]*drV3.Node, len(drDoc.Nodes))
	for _, node := range drDoc.Nodes {
		byId[node.Id] = node
	}
	return byId
}

// Every compact card is sized in whole rows and within the bounds, whatever its type.
func TestCompactCards_SizesStayInBounds(t *testing.T) {
	drDoc := walkTrainTravelGraph(t, true)
	require.NotEmpty(t, drDoc.Nodes)

	for _, node := range drDoc.Nodes {
		if node.Id == "root" {
			continue // the document's card is laid out by the explorer itself.
		}
		assert.GreaterOrEqual(t, node.Width, drV3.NodeMinWidth, node.Id)
		assert.LessOrEqual(t, node.Width, drV3.NodeMaxWidth, node.Id)
		assert.Zero(t, node.Height%drV3.HEIGHT, node.Id)
		assert.GreaterOrEqual(t, node.Height, drV3.HEIGHT, node.Id)
	}
}

// The media types of one response are a column of cards. The two of every
// problem response differ by one character and are drawn at one width, close
// to their text. The classic sizes give them 410 and 395 pixels.
func TestCompactCards_MediaTypesOfOneResponseShareAWidth(t *testing.T) {
	for _, tt := range []struct {
		name      string
		compact   bool
		json, xml int
	}{
		{"compact", true, 252, 252},
		{"classic", false, 410, 395},
	} {
		t.Run(tt.name, func(t *testing.T) {
			drDoc := walkTrainTravelGraph(t, tt.compact)
			pairs := 0
			for _, node := range drDoc.Nodes {
				if node.Type != "response" {
					continue
				}
				var json, xml *drV3.Node
				for _, child := range node.Children {
					switch child.Label {
					case "application/problem+json":
						json = child
					case "application/problem+xml":
						xml = child
					}
				}
				if json == nil || xml == nil {
					continue
				}
				pairs++
				assert.Equal(t, tt.json, json.Width, json.Id)
				assert.Equal(t, tt.xml, xml.Width, xml.Id)
				assert.Equal(t, drV3.HEIGHT, json.Height, json.Id)
				assert.Equal(t, drV3.HEIGHT, xml.Height, xml.Id)
			}
			require.Greater(t, pairs, 0, "expected train-travel graph to include problem responses")
		})
	}
}

// Sizes measured on the compact cards for the same contract, beside the
// classic sizes the same nodes are given.
func TestCompactCards_TrainTravelSizes(t *testing.T) {
	compact := nodesById(walkTrainTravelGraph(t, true))
	classic := nodesById(walkTrainTravelGraph(t, false))

	tests := []struct {
		id                          string
		width, height               int
		classicWidth, classicHeight int
	}{
		{"$.paths['/bookings/{bookingId}']", 228, 100, 254, 100},
		{"$.paths['/bookings/{bookingId}/payment']", 291, 75, 326, 75},
		{"$.paths['/bookings/{bookingId}/payment'].post", 203, 125, 296, 125},
		{"$.paths['/bookings/{bookingId}'].parameters[0]", 207, 100, 240, 100},
		{"$.paths['/bookings'].post.security", 275, 25, 342, 25},
		{"$.components.responses['InternalServerError']", 213, 75, 260, 75},
		{"$.components.schemas['Wrapper-Collection']", 254, 75, 304, 75},
		{"$.components.headers['Cache-Control']", 215, 75, 250, 100},
		{"$.components.securitySchemes['OAuth2']", 120, 75, 200, 75},
		{"$.servers[0]", 427, 75, 560, 75},
		{"$.tags[0]", 120, 50, 125, 50},
		{"$.info.contact", 120, 50, 200, 50},
		{"$.info.license", drV3.NodeMaxWidth, 75, 699, 75},
	}
	for _, tt := range tests {
		node, old := compact[tt.id], classic[tt.id]
		if !assert.NotNil(t, node, tt.id) || !assert.NotNil(t, old, tt.id) {
			continue
		}
		assert.Equal(t, tt.width, node.Width, "compact width of %s", tt.id)
		assert.Equal(t, tt.height, node.Height, "compact height of %s", tt.id)
		assert.Equal(t, tt.classicWidth, old.Width, "classic width of %s", tt.id)
		assert.Equal(t, tt.classicHeight, old.Height, "classic height of %s", tt.id)
	}
}

// The pass runs over every node of a finished graph, so it has to stay cheap
// on a large contract.
func BenchmarkSizeCompactCards(b *testing.B) {
	spec, err := os.ReadFile("../test_specs/stripe.yaml")
	if err != nil {
		b.Skip(err)
	}
	doc, err := libopenapi.NewDocument(spec)
	require.NoError(b, err)
	// the contract builds with warnings. A model is all the walk needs.
	v3Doc, _ := doc.BuildV3Model()
	require.NotNil(b, v3Doc)
	drDoc := NewDrDocumentWithConfig(v3Doc, &DrConfig{BuildGraph: true, UseSchemaCache: true})
	require.NotEmpty(b, drDoc.Nodes)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		drDoc.SizeCompactCards()
	}
}
