// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package v3

import (
	"strings"
	"testing"

	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
	wcModel "github.com/pb33f/libopenapi/what-changed/model"
	"github.com/pb33f/testify/assert"
)

// The expected sizes in this file were measured on the explorer's own cards:
// each is the width the card takes when it is left to fit its content.

func ref(name string) *base.SchemaProxy {
	return base.CreateSchemaProxyRef("#/components/schemas/" + name)
}

func typed(schema *base.Schema) *base.SchemaProxy {
	return base.CreateSchemaProxy(schema)
}

func example() *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: "example"}
}

func place(i int) *int {
	return &i
}

func mediaTypes(names ...string) *orderedmap.Map[string, *v3.MediaType] {
	content := orderedmap.New[string, *v3.MediaType]()
	for _, name := range names {
		content.Set(name, &v3.MediaType{})
	}
	return content
}

func headers(names ...string) *orderedmap.Map[string, *v3.Header] {
	out := orderedmap.New[string, *v3.Header]()
	for _, name := range names {
		out.Set(name, &v3.Header{})
	}
	return out
}

func properties(pairs ...any) *orderedmap.Map[string, *base.SchemaProxy] {
	props := orderedmap.New[string, *base.SchemaProxy]()
	for i := 0; i < len(pairs); i += 2 {
		props.Set(pairs[i].(string), pairs[i+1].(*base.SchemaProxy))
	}
	return props
}

func responsesWith(codes ...string) *v3.Responses {
	out := orderedmap.New[string, *v3.Response]()
	for _, code := range codes {
		out.Set(code, &v3.Response{})
	}
	return &v3.Responses{Codes: out}
}

func TestLineNodeWidth(t *testing.T) {
	tests := []struct {
		label   string
		counted bool
		count   int
		width   int
	}{
		{"Tags", true, 1, 128},
		{"Schemas", true, 11, 161},
		{"Responses", false, 0, 146},
		{"Security Requirements", true, 1, 275},
		{"Security Schemes", true, 1, 232},
		{"OAuth2", false, 0, NodeMinWidth},
		{strings.Repeat("x", 200), false, 0, NodeMaxWidth},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			assert.Equal(t, tt.width, lineNodeWidth(tt.label, tt.counted, tt.count))
		})
	}

	// a label is measured in characters, not bytes.
	assert.Equal(t, lineNodeWidth("Reservations", false, 0), lineNodeWidth("Réservations", false, 0))
	// a count of four digits is printed with a separator.
	assert.Equal(t, 5, digits(1234))
}

// A media type whose schema is a reference is a card of one row, as wide as
// its own name: 24 characters took 410 pixels and 23 took 395 before.
func TestMediaType_CardSize_FollowsItsName(t *testing.T) {
	json := &MediaType{Value: &v3.MediaType{Schema: ref("Problem")}}
	json.Key = "application/problem+json"
	xml := &MediaType{Value: &v3.MediaType{Schema: ref("Problem")}}
	xml.Key = "application/problem+xml"

	h, w := json.CardSize()
	assert.Equal(t, HEIGHT, h)
	assert.Equal(t, 252, w)

	h, w = xml.CardSize()
	assert.Equal(t, HEIGHT, h)
	assert.Equal(t, 244, w)

	// under one response the two are drawn at one width.
	siblings := []*Node{{Type: "mediaType", Width: 252}, {Type: "mediaType", Width: 244}}
	alignSiblingWidths(siblings, nil)
	assert.Equal(t, 252, siblings[0].Width)
	assert.Equal(t, 252, siblings[1].Width)
}

// A schema written in place is drawn inside the media type's card: a row that
// introduces it, then the schema's rows.
func TestMediaType_CardSize_InlineSchema(t *testing.T) {
	m := &MediaType{Value: &v3.MediaType{Schema: typed(&base.Schema{
		AllOf: []*base.SchemaProxy{ref("Wrapper-Collection"), ref("Station")},
	})}}
	m.Key = "application/json"

	h, w := m.CardSize()
	assert.Equal(t, HEIGHT*4, h, "title, Media Type Schema, Polymorphic, No Examples")
	assert.Equal(t, 218, w, "the indented Polymorphic row is the widest")
}

func TestSchema_CardSize(t *testing.T) {
	station := &Schema{Name: "Station", Value: &base.Schema{
		Type:     []string{"object"},
		Required: []string{"id", "name", "address", "country_code"},
		Properties: properties(
			"id", typed(&base.Schema{Type: []string{"string"}, Example: example()}),
			"open", typed(&base.Schema{Type: []string{"boolean"}}),
		),
	}}
	h, w := station.CardSize()
	assert.Equal(t, HEIGHT*2, h, "title and Properties")
	assert.Equal(t, 168, w)

	// a schema with no type that is made of others has no row beyond the ones it draws.
	composed := &Schema{Name: "schema", Value: &base.Schema{
		AllOf: []*base.SchemaProxy{ref("Wrapper-Collection"), ref("Station")},
	}}
	h, w = composed.CardSize()
	assert.Equal(t, HEIGHT*3, h, "title, Polymorphic, No Examples")
	assert.Equal(t, 196, w)

	// one of a parent's polymorphic children says so on a row of its own,
	// whether or not it is polymorphic itself.
	child := &Schema{Name: "object", Value: &base.Schema{
		Type:       []string{"object"},
		Properties: properties("data", typed(&base.Schema{Type: []string{"array"}})),
		AllOf:      []*base.SchemaProxy{ref("Links-Self")},
	}}
	child.PolyType = "allOf"
	h, _ = child.CardSize()
	assert.Equal(t, HEIGHT*5, h, "title, Properties, Polymorphic, Poly, No Examples")

	// a schema with no name of its own is titled "Schema".
	unnamed := &Schema{Value: &base.Schema{Type: []string{"string"}, Example: example()}}
	h, w = unnamed.CardSize()
	assert.Equal(t, HEIGHT*2, h, "title and Examples")
	assert.Equal(t, 160, w)
}

// The card reads a property as it is written, so a reference never counts as
// an example, whatever the schema it points to holds.
func TestSchemaRows_ReferencedPropertyIsNotCovered(t *testing.T) {
	covered := base.CreateSchemaProxyRefWithSchema("#/components/schemas/Id",
		&base.Schema{Type: []string{"string"}, Example: example()})
	schema := &Schema{Name: "Booking", Value: &base.Schema{
		Type:       []string{"object"},
		Properties: properties("id", covered),
	}}
	height, _ := schema.CardSize()
	assert.Equal(t, HEIGHT*3, height, "title, Properties, No Examples")
}

// A card of one line keeps the width measured for its label and gains a row only
// for changes, as the classic card does.
func TestFoundation_CardSize(t *testing.T) {
	f := &Foundation{Node: &Node{Width: lineNodeWidth("Security Requirements", true, 1)}}
	h, w := f.CardSize()
	assert.Equal(t, HEIGHT, h)
	assert.Equal(t, 275, w)

	f.Node.Changes = append(f.Node.Changes, &wcModel.TagChanges{})
	h, _ = f.CardSize()
	assert.Equal(t, HEIGHT*2, h)

	h, w = (&Foundation{}).CardSize()
	assert.Equal(t, HEIGHT, h)
	assert.Equal(t, NodeMinWidth, w)
}

func TestHeader_CardSize(t *testing.T) {
	plain := &Header{Value: &v3.Header{}}
	plain.Key = "X-Request-Id"
	h, _ := plain.CardSize()
	assert.Equal(t, HEIGHT, h, "a header with nothing to show is its title")

	inline := &Header{Value: &v3.Header{Schema: typed(&base.Schema{
		Type:     []string{"string"},
		Examples: []*yaml.Node{example()},
	})}}
	inline.Key = "Cache-Control"
	h, w := inline.CardSize()
	assert.Equal(t, HEIGHT*3, h, "title, Header Schema, Examples")
	assert.Equal(t, 215, w)

	referenced := &Header{Value: &v3.Header{Required: true, Schema: ref("RateLimit")}}
	referenced.Key = "RateLimit"
	h, _ = referenced.CardSize()
	assert.Equal(t, HEIGHT*3, h, "title, Required, and one line naming the schema")
}

func TestOperation_CardSize(t *testing.T) {
	op := &Operation{Value: &v3.Operation{
		OperationId: "get-stations",
		Tags:        []string{"Stations"},
		Parameters:  make([]*v3.Parameter, 5),
		Responses:   responsesWith("200", "400", "401", "403", "429", "500"),
	}}
	op.PathSegment = "get"
	h, w := op.CardSize()
	assert.Equal(t, HEIGHT*5, h, "title, ID, Parameters, Responses, Tags")
	assert.Equal(t, 144, w, "the Parameters row is the widest")

	// a long operation id is drawn in the smaller face.
	op.Value.OperationId = "create-booking-payment"
	_, w = op.CardSize()
	assert.Equal(t, 203, w)
}

func TestPathItem_CardSize(t *testing.T) {
	p := &PathItem{Value: &v3.PathItem{}}
	p.Key = "/bookings/{bookingId}"
	p.Get = &Operation{Value: &v3.Operation{Responses: responsesWith("200", "400", "401", "403", "404", "429", "500")}}
	p.Delete = &Operation{Value: &v3.Operation{Responses: responsesWith("204")}}
	p.Parameters = make([]*Parameter, 1)

	h, w := p.CardSize()
	assert.Equal(t, HEIGHT*4, h, "title, GET, DELETE, Path Parameters")
	assert.Equal(t, 228, w)
}

func TestParameter_CardSize(t *testing.T) {
	required := true
	inPath := &Parameter{Value: &v3.Parameter{
		Name: "bookingId", In: "path", Required: &required,
		Schema: typed(&base.Schema{Type: []string{"string"}}),
	}}
	inPath.Index = place(0)
	h, w := inPath.CardSize()
	assert.Equal(t, HEIGHT*4, h, "title, Name, In, Required")
	assert.Equal(t, 207, w, "the title carries the name, its place and its type")

	inQuery := &Parameter{Value: &v3.Parameter{
		Name: "page", In: "query",
		Schema: typed(&base.Schema{Type: []string{"integer"}}),
	}}
	inQuery.Key = "page"
	h, w = inQuery.CardSize()
	assert.Equal(t, HEIGHT*3, h, "title, Name, In")
	assert.Equal(t, 167, w, "the In row is the widest: it says QUERY STRING")
}

func TestResponse_CardSize(t *testing.T) {
	bare := &Response{Value: &v3.Response{}}
	bare.Key = "204"
	h, w := bare.CardSize()
	assert.Equal(t, HEIGHT, h)
	assert.Equal(t, NodeMinWidth, w)

	full := &Response{Value: &v3.Response{
		Content: mediaTypes("application/problem+json", "application/problem+xml"),
		Headers: headers("RateLimit"),
	}}
	full.Key = "InternalServerError"
	h, w = full.CardSize()
	assert.Equal(t, HEIGHT*3, h, "title, Media Types, Headers")
	assert.Equal(t, 213, w)
}

func TestRequestBody_CardSize(t *testing.T) {
	required := true
	body := &RequestBody{Value: &v3.RequestBody{Required: &required, Content: mediaTypes("application/json")}}
	h, w := body.CardSize()
	assert.Equal(t, HEIGHT*3, h, "title, Required, Media Types")
	assert.Equal(t, 158, w)
}

// A security scheme's card shows its key and its type. The name of the header
// or query parameter an API key travels in is not on the card.
func TestSecurityScheme_CardSize(t *testing.T) {
	scheme := &SecurityScheme{Value: &v3.SecurityScheme{
		Type: "apiKey",
		Name: "X-A-Very-Long-Header-Name-That-The-Card-Never-Shows",
	}}
	scheme.Key = "ApiKey"
	h, w := scheme.CardSize()
	assert.Equal(t, HEIGHT*2, h, "title and type")
	assert.Equal(t, NodeMinWidth, w)
}

func TestServer_CardSize(t *testing.T) {
	server := &Server{Value: &v3.Server{URL: "https://try.microcks.io/rest/Train+Travel+API/1.0.0"}}
	server.Index = place(0)
	h, w := server.CardSize()
	assert.Equal(t, HEIGHT*2, h, "title and address")
	assert.Equal(t, 427, w, "51 characters took 560 pixels before")
}

// A tag's name is a row of the card. A name of 14 to 25 characters was cut off
// by a card 125 pixels wide.
func TestTag_CardSize(t *testing.T) {
	tag := &Tag{Value: &base.Tag{Name: "Stations"}}
	tag.Index = place(0)
	h, w := tag.CardSize()
	assert.Equal(t, HEIGHT*2, h)
	assert.Equal(t, NodeMinWidth, w)

	tag.Value.Name = "Payments and Refunds"
	_, w = tag.CardSize()
	assert.Equal(t, 171, w)
}

func TestContactAndLicense_CardSize(t *testing.T) {
	contact := &Contact{Value: &base.Contact{Name: "Train Support"}}
	h, w := contact.CardSize()
	assert.Equal(t, HEIGHT*2, h)
	assert.Equal(t, NodeMinWidth, w)

	license := &License{Value: &base.License{
		Name:       "Creative Commons Attribution-NonCommercial-ShareAlike 4.0 International",
		Identifier: "CC-BY-NC-SA-4.0",
	}}
	h, w = license.CardSize()
	assert.Equal(t, HEIGHT*3, h, "title, name, identifier")
	assert.Equal(t, NodeMaxWidth, w, "a name too long for the widest card is left to the card to cut")
}

func TestAlignSiblingWidths(t *testing.T) {
	nodes := []*Node{
		{Type: "schema", Width: 254},
		{Type: "schema", Width: 207},
		{Type: "schema", Width: 192},
		{Type: "schema", Width: 145},
		nil,
		{Type: "response", Width: 213},
		{Type: "response", Width: 158},
		{Type: "example", Width: 128},
	}
	scratch := alignSiblingWidths(nodes, nil)

	assert.Equal(t, 254, nodes[0].Width)
	assert.Equal(t, 254, nodes[1].Width, "within the tolerance of the widest")
	assert.Equal(t, 192, nodes[2].Width, "beyond it: leads the next group")
	assert.Equal(t, 192, nodes[3].Width)
	assert.Equal(t, 213, nodes[5].Width)
	assert.Equal(t, 158, nodes[6].Width, "a different type is never matched to schemas, and 55 apart is too far")
	assert.Equal(t, 128, nodes[7].Width)

	// one card has nothing to match, and the scratch list is reused.
	alone := []*Node{{Type: "schema", Width: 150}}
	scratch = alignSiblingWidths(alone, scratch)
	assert.Empty(t, scratch)
	assert.Equal(t, 150, alone[0].Width)
}

// A container node borrows the model it sits in: "Parameters" under an
// operation carries the operation. Only a model's own node takes its size.
func TestSizeCompactCards(t *testing.T) {
	op := &Operation{Value: &v3.Operation{OperationId: "get-stations", Parameters: make([]*v3.Parameter, 5)}}
	op.PathSegment = "get"
	own := &Node{Label: "GET", Type: "operation", Width: 216, Height: 75, DrInstance: op}
	op.Node = own
	container := &Node{Label: "Parameters", Type: "parameters", IsArray: true, ArrayValues: 5, Width: 232, Height: 25, DrInstance: op}
	bare := &Node{Label: "Tags", Type: "tags", IsArray: true, ArrayValues: 1, Width: 172, Height: 50}
	own.Children = []*Node{container, bare}

	SizeCompactCards([]*Node{own, container, nil, bare})

	assert.Equal(t, 144, own.Width)
	assert.Equal(t, HEIGHT*3, own.Height, "title, ID, Parameters")
	assert.Equal(t, 180, container.Width, "icon, label, a count of one digit and the control")
	assert.Equal(t, 25, container.Height)
	assert.Equal(t, 128, bare.Width)
	assert.Equal(t, 50, bare.Height, "a card of one line keeps the height the walk gave it")
}
