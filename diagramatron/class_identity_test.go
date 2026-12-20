// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package diagramatron

import (
	"context"
	"os"
	"sort"
	"testing"

	"github.com/pb33f/doctor/model"
	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// identityModels are the two ways a document is built before it is drawn. A
// shared component has one path in the second and a path per use in the first,
// so every identity test runs under both.
var identityModels = []struct {
	name   string
	config *model.DrConfig
}{
	{name: "default", config: nil},
	{name: "schema cache and deterministic paths", config: &model.DrConfig{UseSchemaCache: true, DeterministicPaths: true}},
}

func buildIdentityDocument(t *testing.T, spec []byte, config *model.DrConfig) *v3.Document {
	t.Helper()
	doc, err := libopenapi.NewDocument(spec)
	require.NoError(t, err)
	v3Model, errs := doc.BuildV3Model()
	require.Empty(t, errs)
	var drDoc *model.DrDocument
	if config == nil {
		drDoc = model.NewDrDocument(v3Model)
	} else {
		copied := *config
		drDoc = model.NewDrDocumentWithConfig(v3Model, &copied)
	}
	require.NotNil(t, drDoc)
	require.NotNil(t, drDoc.V3Document)
	return drDoc.V3Document
}

func trainTravelDocument(t *testing.T, config *model.DrConfig) *v3.Document {
	t.Helper()
	spec, err := os.ReadFile("../test_specs/train-travel.yaml")
	require.NoError(t, err)
	return buildIdentityDocument(t, spec, config)
}

// trainTravelEntries are the objects whose diagrams must hold together, by the path Specimen asks for.
func trainTravelEntries(t *testing.T, doc *v3.Document) map[string]v3.Foundational {
	t.Helper()
	operation := func(path string, post bool) v3.Foundational {
		item := doc.Paths.PathItems.GetOrZero(path)
		require.NotNil(t, item, path)
		op := item.Get
		if post {
			op = item.Post
		}
		require.NotNil(t, op, path)
		return op
	}
	return map[string]v3.Foundational{
		"$":                         doc,
		"$.paths['/stations'].get":  operation("/stations", false),
		"$.paths['/bookings'].post": operation("/bookings", true),
		"$.paths['/bookings/{bookingId}/payment'].post": operation("/bookings/{bookingId}/payment", true),
	}
}

// requireConnectedDiagram fails when a relation names a class that is not
// drawn, or when a class of a diagram with more than one class joins nothing.
func requireConnectedDiagram(t *testing.T, diagram *MermaidDiagram) {
	t.Helper()
	require.NotNil(t, diagram)
	require.NotEmpty(t, diagram.Classes)

	joined := make(map[string]bool)
	var dangling []string
	for _, relation := range diagram.Relationships {
		joined[relation.SourceID()] = true
		joined[relation.TargetID()] = true
		if !diagram.HasClass(relation.SourceID()) || !diagram.HasClass(relation.TargetID()) {
			dangling = append(dangling, relation.Render())
		}
	}
	assert.Empty(t, dangling, "relations to a class that is not drawn")

	if len(diagram.Classes) == 1 {
		return
	}
	var stray []string
	for id := range diagram.Classes {
		if !joined[id] {
			stray = append(stray, id)
		}
	}
	sort.Strings(stray)
	assert.Empty(t, stray, "classes with no relation")
}

func hasRelation(diagram *MermaidDiagram, rendered string) bool {
	for _, relation := range diagram.Relationships {
		if relation.Render() == "  "+rendered {
			return true
		}
	}
	return false
}

func TestTrainTravel_DiagramsHoldTogether(t *testing.T) {
	for _, built := range identityModels {
		doc := trainTravelDocument(t, built.config)
		for path, entry := range trainTravelEntries(t, doc) {
			t.Run(built.name+" "+path, func(t *testing.T) {
				requireConnectedDiagram(t, Mermaidify(context.Background(), entry, DefaultMermaidConfig()))
			})
		}
	}
}

func TestTrainTravel_ComponentSchemasKeepTheirNames(t *testing.T) {
	for _, built := range identityModels {
		t.Run(built.name, func(t *testing.T) {
			entries := trainTravelEntries(t, trainTravelDocument(t, built.config))

			stations := Mermaidify(context.Background(), entries["$.paths['/stations'].get"], DefaultMermaidConfig())
			require.True(t, stations.HasClass("Problem"), "#/components/schemas/Problem is drawn as Problem")
			assert.Equal(t, "Problem", stations.Classes["Problem"].Name)
			assert.Equal(t, []string{"object"}, stations.Classes["Problem"].Annotations)
			for _, code := range []string{"400", "401", "403", "429", "500"} {
				assert.False(t, stations.HasClass("GetStations"+code+"Response"), "a referenced schema is not named after the %s response", code)
			}

			payment := Mermaidify(context.Background(), entries["$.paths['/bookings/{bookingId}/payment'].post"], DefaultMermaidConfig())
			require.True(t, payment.HasClass("BookingPayment"), "#/components/schemas/BookingPayment is drawn as BookingPayment")
			assert.False(t, payment.HasClass("CreateBookingPaymentRequest"), "a referenced schema is not named after the request body")
			assert.True(t, hasRelation(payment, "create_booking_payment_RequestBody --> BookingPayment : application/json"))
			assert.True(t, hasRelation(payment, "BookingPayment <|-- CreateBookingPayment200Response : extends"))

			bookings := Mermaidify(context.Background(), entries["$.paths['/bookings'].post"], DefaultMermaidConfig())
			require.True(t, bookings.HasClass("Booking"))
			assert.False(t, bookings.HasClass("CreateBookingRequest"))
			assert.True(t, hasRelation(bookings, "Booking <|-- CreateBooking201Response : extends"))

			root := Mermaidify(context.Background(), entries["$"], DefaultMermaidConfig())
			doc := entries["$"].(*v3.Document)
			for pair := doc.Components.Schemas.First(); pair != nil; pair = pair.Next() {
				id := sanitizeID(pair.Key())
				require.True(t, root.HasClass(id), "component schema %s is drawn under its own name", pair.Key())
				assert.True(t, hasRelation(root, "Components *-- "+id+" : schema"), pair.Key())
			}
		})
	}
}

func TestTrainTravel_InlineSchemasKeepSemanticNames(t *testing.T) {
	for _, built := range identityModels {
		t.Run(built.name, func(t *testing.T) {
			entries := trainTravelEntries(t, trainTravelDocument(t, built.config))

			stations := Mermaidify(context.Background(), entries["$.paths['/stations'].get"], DefaultMermaidConfig())
			require.True(t, stations.HasClass("GetStations200Response"))
			assert.True(t, hasRelation(stations, "get_stations_200 --> GetStations200Response : content"),
				"a response is joined to the schema of its body")

			bookings := Mermaidify(context.Background(), entries["$.paths['/bookings'].post"], DefaultMermaidConfig())
			require.True(t, bookings.HasClass("CreateBooking201Response"))
			assert.True(t, hasRelation(bookings, "create_booking_201 --> CreateBooking201Response : content"))

			payment := Mermaidify(context.Background(), entries["$.paths['/bookings/{bookingId}/payment'].post"], DefaultMermaidConfig())
			require.True(t, payment.HasClass("CreateBookingPayment200Response"))
			assert.True(t, hasRelation(payment, "create_booking_payment_200 --> CreateBookingPayment200Response : application/json"))
		})
	}
}

func TestTrainTravel_SharedResponseHasOneClass(t *testing.T) {
	for _, built := range identityModels {
		t.Run(built.name, func(t *testing.T) {
			doc := trainTravelDocument(t, built.config)
			root := Mermaidify(context.Background(), doc, DefaultMermaidConfig())

			// every component response is one class, named by its component
			for pair := doc.Components.Responses.First(); pair != nil; pair = pair.Next() {
				require.True(t, root.HasClass(pair.Key()), pair.Key())
				assert.Equal(t, pair.Key(), root.Classes[pair.Key()].Name)
				assert.True(t, hasRelation(root, "Components *-- "+pair.Key()+" : response"), pair.Key())
			}

			// every operation that answers 400 points at that one class
			for _, responses := range []string{
				"paths__stations_get_responses",
				"paths__trips_get_responses",
				"paths__bookings_get_responses",
				"paths__bookings_post_responses",
				"paths__bookings__bookingId__get_responses",
				"paths__bookings__bookingId__delete_responses",
				"paths__bookings__bookingId__payment_post_responses",
			} {
				assert.True(t, hasRelation(root, responses+" *-- BadRequest : 400"), responses)
			}
			for id := range root.Classes {
				assert.NotRegexp(t, `_(400|401|403|404|409|429|500)$`, id, "a shared response is not named after an operation")
			}
			for _, relation := range root.Relationships {
				assert.NotEqual(t, "circular", relation.Label, "a shared object is not a circular reference: %s", relation.Render())
			}
			assert.True(t, hasRelation(root, "Document *-- Paths"))
			assert.True(t, hasRelation(root, "Document *-- Components"))
		})
	}
}

func TestTrainTravel_HeaderSchemaIsNotNamedAfterItsResponse(t *testing.T) {
	for _, built := range identityModels {
		t.Run(built.name, func(t *testing.T) {
			entries := trainTravelEntries(t, trainTravelDocument(t, built.config))
			stations := Mermaidify(context.Background(), entries["$.paths['/stations'].get"], DefaultMermaidConfig())

			// the 429 response is the shared TooManyRequests response; its body is Problem
			assert.False(t, stations.HasClass("GetStations429Response"))
			assert.True(t, hasRelation(stations, "paths__stations_get_responses *-- TooManyRequests : 429"))
			assert.True(t, hasRelation(stations, "TooManyRequests --> Problem : content"))

			// the string schema belongs to the Retry-After header, and is named after it
			require.True(t, stations.HasClass("Retry_After_schema"))
			assert.Equal(t, []string{"string"}, stations.Classes["Retry_After_schema"].Annotations)
			assert.True(t, hasRelation(stations, "TooManyRequests o-- Retry_After : header"))
			assert.True(t, hasRelation(stations, "Retry_After *-- Retry_After_schema : schema"))

			// each parameter has its own schema class, not one shared "schema"
			assert.False(t, stations.HasClass("schema"))
			assert.Equal(t, []string{"integer"}, stations.Classes["page_schema"].Annotations)
			assert.Equal(t, []string{"string"}, stations.Classes["search_schema"].Annotations)
		})
	}
}

const identitySpec = `openapi: 3.1.0
info:
  title: Things
  version: 1.0.0
paths:
  /things:
    post:
      operationId: create-thing
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                name:
                  type: string
      responses:
        '201':
          description: Made
          content:
            application/json:
              schema:
                type: object
                properties:
                  id:
                    type: string
        '400':
          $ref: '#/components/responses/Problem'
        '404':
          $ref: '#/components/responses/NotFound'
    put:
      operationId: replace-thing
      requestBody:
        $ref: '#/components/requestBodies/ThingBody'
      responses:
        '200':
          description: Replaced
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ThingAlias'
        '202':
          description: Its schema is a single choice
          content:
            application/json:
              schema:
                anyOf:
                  - $ref: '#/components/schemas/Thing'
        '400':
          $ref: '#/components/responses/Problem'
        '404':
          $ref: '#/components/responses/NotFound'
components:
  schemas:
    Problem:
      type: object
      properties:
        detail:
          type: string
    Thing:
      type: object
      properties:
        name:
          type: string
    ThingAlias:
      $ref: '#/components/schemas/Thing'
  responses:
    Problem:
      description: Shares its name with a schema
      headers:
        Retry-After:
          schema:
            type: string
      content:
        application/json:
          schema:
            $ref: '#/components/schemas/Problem'
        application/xml:
          schema:
            $ref: '#/components/schemas/Problem'
    NotFound:
      description: Its schema is written inline
      content:
        application/json:
          schema:
            type: object
            properties:
              missing:
                type: string
  requestBodies:
    ThingBody:
      content:
        application/json:
          schema:
            $ref: '#/components/schemas/Thing'
        text/plain; charset=utf-8:
          schema:
            type: string
`

func TestClassIdentity_InlineBodiesAreNamedAfterTheirOperation(t *testing.T) {
	for _, built := range identityModels {
		t.Run(built.name, func(t *testing.T) {
			doc := buildIdentityDocument(t, []byte(identitySpec), built.config)
			post := Mermaidify(context.Background(), doc.Paths.PathItems.GetOrZero("/things").Post, DefaultMermaidConfig())
			requireConnectedDiagram(t, post)

			require.True(t, post.HasClass("CreateThingRequest"))
			require.True(t, post.HasClass("CreateThing201Response"))
			assert.True(t, hasRelation(post, "create_thing_RequestBody --> CreateThingRequest : application/json"))
			assert.True(t, hasRelation(post, "create_thing_201 --> CreateThing201Response : application/json"))
		})
	}
}

func TestClassIdentity_SharedComponentsKeepOneClass(t *testing.T) {
	for _, built := range identityModels {
		t.Run(built.name, func(t *testing.T) {
			doc := buildIdentityDocument(t, []byte(identitySpec), built.config)
			item := doc.Paths.PathItems.GetOrZero("/things")

			for name, entry := range map[string]v3.Foundational{"post": item.Post, "put": item.Put, "document": doc} {
				diagram := Mermaidify(context.Background(), entry, DefaultMermaidConfig())
				requireConnectedDiagram(t, diagram)

				// a response that shares its name with a schema does not take the schema's class
				require.True(t, diagram.HasClass("Problem"), name)
				require.True(t, diagram.HasClass("Problem_response"), name)
				assert.Equal(t, []string{"object"}, diagram.Classes["Problem"].Annotations, name)
				assert.True(t, hasRelation(diagram, "Problem_response --> Problem : content"), name)
				assert.True(t, hasRelation(diagram, "Problem_response o-- Retry_After : header"), name)
				assert.True(t, hasRelation(diagram, "Retry_After *-- Retry_After_schema : schema"), name)

				// a schema written inline in a shared response is named after the response, not an operation
				require.True(t, diagram.HasClass("NotFound"), name)
				require.True(t, diagram.HasClass("NotFound_schema"), name)
				assert.True(t, hasRelation(diagram, "NotFound --> NotFound_schema : application/json"), name)
				assert.False(t, diagram.HasClass("CreateThing404Response"), name)
				assert.False(t, diagram.HasClass("ReplaceThing404Response"), name)
			}

			put := Mermaidify(context.Background(), item.Put, DefaultMermaidConfig())
			// a shared request body keeps its component name
			require.True(t, put.HasClass("ThingBody"))
			assert.Equal(t, "ThingBody", put.Classes["ThingBody"].Name)
			assert.True(t, hasRelation(put, "paths__things_put --> ThingBody : request"))
			assert.True(t, hasRelation(put, "ThingBody --> Thing : application/json"))
			// parameters of a media type are dropped from the label: Mermaid ends a label at ";"
			assert.True(t, hasRelation(put, "ThingBody --> ThingBody_schema : text/plain"))
			assert.False(t, put.HasClass("ReplaceThingRequest"))
			// a component that only points at another component keeps its own name
			require.True(t, put.HasClass("ThingAlias"))
			assert.True(t, hasRelation(put, "replace_thing_200 --> ThingAlias : application/json"))

			// a single choice draws no class of its own: the response joins the choice
			assert.True(t, hasRelation(put, "replace_thing_202 --> Thing : application/json"))

			root := Mermaidify(context.Background(), doc, DefaultMermaidConfig())
			assert.True(t, hasRelation(root, "Components *-- ThingAlias : schema"))
			assert.True(t, hasRelation(root, "Components *-- Problem_response : response"))
			assert.True(t, hasRelation(root, "Components *-- ThingBody : requestBody"))
			assert.True(t, hasRelation(root, "paths__things_post_responses *-- Problem_response : 400"))
			assert.True(t, hasRelation(root, "paths__things_put_responses *-- Problem_response : 400"))
		})
	}
}

func TestRelationLabel(t *testing.T) {
	assert.Equal(t, "application/json", relationLabel("application/json"))
	assert.Equal(t, "text/plain", relationLabel("text/plain; charset=utf-8"))
	assert.Equal(t, "", relationLabel(""))
}
