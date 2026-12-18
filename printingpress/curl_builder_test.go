package printingpress

import (
	"encoding/json"
	"strings"
	"testing"

	. "github.com/pb33f/doctor/printingpress/curl"
	. "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func TestBuildCurlCommandsBasicGet(t *testing.T) {
	op := &OperationPage{
		Method: "GET",
		Path:   "/burgers/{id}",
		Parameters: []*ParameterInfo{
			{Name: "id", In: "path", SchemaJSON: `{"type":"string","example":"abc123"}`},
			{Name: "limit", In: "query", SchemaJSON: `{"type":"integer","default":10}`},
		},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, nil)
	require.Len(t, variants, 1)

	cmd := variants[0].Command
	assert.Contains(t, cmd, "curl")
	assert.NotContains(t, cmd, "-X GET")
	assert.Contains(t, cmd, "'https://api.example.com/burgers/abc123?limit=10'")
}

func TestBuildCurlCommandsPostJSONBody(t *testing.T) {
	op := &OperationPage{
		Method: "POST",
		Path:   "/burgers",
		RequestBody: &RequestBodyInfo{
			Content: []*MediaTypeInfo{
				{MediaType: "application/json", MockJSON: "{\n  \"name\": \"cheese\"\n}"},
			},
		},
		Responses: []*ResponseInfo{
			{StatusCode: "201", Content: []*MediaTypeInfo{{MediaType: "application/json"}}},
		},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, nil)
	require.Len(t, variants, 1)

	cmd := variants[0].Command
	assert.Contains(t, cmd, "curl -X POST")
	assert.Contains(t, cmd, "-H 'Content-Type: application/json'")
	assert.Contains(t, cmd, "-H 'Accept: application/json'")
	assert.Contains(t, cmd, `-d '{"name":"cheese"}'`)
}

func TestBuildCurlCommandsJSONPatchUsesDerivedPayloadAndContentType(t *testing.T) {
	op := &OperationPage{
		Method: "PATCH",
		Path:   "/auth-org/lockout-config",
		RequestBody: &RequestBodyInfo{
			Content: []*MediaTypeInfo{
				{
					MediaType: "application/json-patch+json; charset=utf-8",
					MockJSON:  `[{"op":"replace","path":"/maximumAttempts","value":"7,"},{"op":"add","path":"/lockoutDuration","value":35}]`,
				},
			},
		},
		Responses: []*ResponseInfo{
			{
				StatusCode: "200",
				Content: []*MediaTypeInfo{
					{
						MediaType:  "application/json",
						SchemaJSON: `{"type":"object","properties":{"lockoutDuration":{"type":"integer","example":15},"lockoutWindow":{"type":"integer","example":5},"maximumAttempts":{"type":"integer","example":5}}}`,
						MockJSON:   `{"lockoutDuration":15,"lockoutWindow":5,"maximumAttempts":5}`,
					},
				},
			},
		},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, nil)
	require.Len(t, variants, 1)

	cmd := variants[0].Command
	assert.Contains(t, cmd, "-H 'Content-Type: application/json-patch+json; charset=utf-8'")
	assert.Contains(t, cmd, `-d '[{"op":"replace","path":"/maximumAttempts","value":5},{"op":"replace","path":"/lockoutDuration","value":15}]'`)
	assert.NotContains(t, cmd, `"7,"`)
}

func TestBuildCurlCommandsSecurityGroupsCreateVariants(t *testing.T) {
	op := &OperationPage{
		Method: "GET",
		Path:   "/burgers",
	}
	globalSecurity := []*SecurityRequirementGroup{
		{Requirements: []*SecurityRequirement{{SchemeType: "http", Scheme: "bearer", Name: "bearerAuth"}}},
		{Requirements: []*SecurityRequirement{{SchemeType: "apiKey", In: "header", ParameterName: "X-Api-Key", Name: "apiKeyAuth"}}},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, globalSecurity)
	require.Len(t, variants, 2)
	assert.Contains(t, variants[0].Command+variants[1].Command, "Authorization: Bearer YOUR_TOKEN")
	assert.Contains(t, variants[0].Command+variants[1].Command, "X-Api-Key: YOUR_API_KEY")
}

func TestBuildCurlCommandsShowsIdenticalBearerChoicesOnce(t *testing.T) {
	site := pressFromSpec(t, `openapi: 3.1.0
info: {title: Catalog, version: "1"}
paths:
  /items:
    get:
      security:
        - personalToken: []
        - serviceToken: []
      responses:
        "200": {description: Items}
components:
  securitySchemes:
    personalToken: {type: http, scheme: bearer, bearerFormat: Personal}
    serviceToken: {type: http, scheme: bearer, bearerFormat: Service}
`)
	require.Len(t, site.Operations, 1)
	op := site.Operations[0]
	require.Len(t, op.SecurityGroups, 2)
	var variants []*CurlVariant
	require.NoError(t, json.Unmarshal([]byte(op.CurlJSON), &variants))
	require.Len(t, variants, 1)
	assert.Equal(t, "Bearer Auth", variants[0].SecurityLabel)
	assert.Contains(t, variants[0].Command, "Authorization: Bearer YOUR_TOKEN")
	html := curlCommand(op.CurlJSON)
	assert.NotContains(t, html, "pp-curl-select")
	assert.Equal(t, 1, strings.Count(html, "<pp-terminal-example "))
}

func TestBuildCurlCommandsPreservesDistinctChoicesInOrder(t *testing.T) {
	servers := []*ServerInfo{{URL: "https://api.example.com"}, {URL: "https://preview.example.com"}}
	groups := []*SecurityRequirementGroup{
		{Requirements: []*SecurityRequirement{{SchemeType: "http", Scheme: "bearer"}}},
		{Requirements: []*SecurityRequirement{{SchemeType: "apiKey", In: "header", ParameterName: "key"}}},
		{Requirements: []*SecurityRequirement{{SchemeType: "http", Scheme: "bearer"}}},
		{Requirements: []*SecurityRequirement{{SchemeType: "openIdConnect"}}},
		{Requirements: []*SecurityRequirement{{SchemeType: "apiKey", In: "query", ParameterName: "key"}}},
	}
	variants := BuildCurlCommands(&OperationPage{Path: "/items"}, servers, groups)
	require.Len(t, variants, 8)
	for i, server := range servers {
		first := i * 4
		for j, label := range []string{"Bearer Auth", "key", "OpenID Connect", "key"} {
			assert.Equal(t, server.URL, variants[first+j].ServerURL)
			assert.Equal(t, label, variants[first+j].SecurityLabel)
		}
		assert.Equal(t, variants[first].Command, variants[first+2].Command)
		assert.Contains(t, variants[first+1].Command, "key: YOUR_API_KEY")
		assert.Contains(t, variants[first+3].Command, "?key=YOUR_API_KEY")
	}
}

func TestBuildCurlCommandsRespectsExplicitUnauthenticatedOverride(t *testing.T) {
	op := &OperationPage{
		Method:              "GET",
		Path:                "/burgers",
		HasSecurityOverride: true,
		SecurityGroups:      []*SecurityRequirementGroup{},
	}
	globalSecurity := []*SecurityRequirementGroup{
		{Requirements: []*SecurityRequirement{{SchemeType: "http", Scheme: "bearer", Name: "bearerAuth"}}},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, globalSecurity)
	require.Len(t, variants, 1)
	assert.NotContains(t, variants[0].Command, "Authorization: Bearer YOUR_TOKEN")
	assert.Equal(t, "No Auth", variants[0].SecurityLabel)
}

func TestBuildCurlCommandsGroupedAndSecurityUsesSingleCommand(t *testing.T) {
	op := &OperationPage{
		Method: "GET",
		Path:   "/burgers",
	}
	group := []*SecurityRequirementGroup{
		{Requirements: []*SecurityRequirement{
			{SchemeType: "http", Scheme: "bearer", Name: "bearerAuth"},
			{SchemeType: "apiKey", In: "header", ParameterName: "X-Api-Key", Name: "apiKeyAuth"},
		}},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, group)
	require.Len(t, variants, 1)
	assert.Contains(t, variants[0].Command, "Authorization: Bearer YOUR_TOKEN")
	assert.Contains(t, variants[0].Command, "X-Api-Key: YOUR_API_KEY")
	assert.Equal(t, "Bearer Auth + apiKeyAuth", variants[0].SecurityLabel)
}

func TestBuildCurlCommandsApiKeyLabelsUseDistinctNames(t *testing.T) {
	op := &OperationPage{
		Method: "GET",
		Path:   "/accounts",
	}
	group := []*SecurityRequirementGroup{
		{Requirements: []*SecurityRequirement{
			{SchemeType: "apiKey", In: "header", ParameterName: "X-Client-Id", Name: "clientId"},
			{SchemeType: "apiKey", In: "header", ParameterName: "X-Secret", Name: "secret"},
			{SchemeType: "apiKey", In: "header", ParameterName: "Plaid-Version", Name: "plaidVersion"},
		}},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{Description: "Production", URL: "https://api.example.com"}}, group)
	require.Len(t, variants, 1)
	assert.Equal(t, "clientId + secret + plaidVersion", variants[0].SecurityLabel)
}

func TestBuildCurlCommandsUsesServerVariables(t *testing.T) {
	op := &OperationPage{
		Method: "GET",
		Path:   "/burgers",
	}
	servers := []*ServerInfo{{
		URL: "https://{region}.api.example.com/{version}",
		Variables: []*ServerVariableInfo{
			{Name: "region", Default: "us"},
			{Name: "version", Enum: []string{"v1"}},
		},
	}}

	variants := BuildCurlCommands(op, servers, nil)
	require.Len(t, variants, 1)
	assert.Contains(t, variants[0].Command, "https://us.api.example.com/v1/burgers")
}

func TestBuildCurlCommandsEscapesSingleQuotesInJSONBody(t *testing.T) {
	op := &OperationPage{
		Method: "POST",
		Path:   "/burgers",
		RequestBody: &RequestBodyInfo{
			Content: []*MediaTypeInfo{
				{MediaType: "application/json", MockJSON: `{"name":"chef's special"}`},
			},
		},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, nil)
	require.Len(t, variants, 1)
	assert.Contains(t, variants[0].Command, `chef'\''s special`)
}

func TestBuildCurlCommandsOmitsBodyForGet(t *testing.T) {
	op := &OperationPage{
		Method: "GET",
		Path:   "/burgers",
		RequestBody: &RequestBodyInfo{
			Content: []*MediaTypeInfo{
				{MediaType: "application/json", MockJSON: `{"name":"cheese"}`},
			},
		},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, nil)
	require.Len(t, variants, 1)
	assert.NotContains(t, variants[0].Command, "-d ")
	assert.NotContains(t, variants[0].Command, "Content-Type")
}

func TestBuildCurlCommandsCombinesCookieValues(t *testing.T) {
	op := &OperationPage{
		Method: "GET",
		Path:   "/burgers",
		Parameters: []*ParameterInfo{
			{Name: "session", In: "cookie", SchemaJSON: `{"type":"string","default":"abc"}`},
		},
	}
	security := []*SecurityRequirementGroup{
		{Requirements: []*SecurityRequirement{{SchemeType: "apiKey", In: "cookie", ParameterName: "apiKey"}}},
	}

	variants := BuildCurlCommands(op, []*ServerInfo{{URL: "https://api.example.com"}}, security)
	require.Len(t, variants, 1)
	assert.Contains(t, variants[0].Command, "-b 'session=abc; apiKey=YOUR_API_KEY'")
}

func TestBuildCurlCommandsHandlesNilInputs(t *testing.T) {
	assert.Nil(t, BuildCurlCommands(nil, nil, nil))

	variants := BuildCurlCommands(&OperationPage{}, nil, nil)
	require.Len(t, variants, 1)
	assert.True(t, strings.Contains(variants[0].Command, "https://api.example.com"))
}

func TestBuildCurlCommandsPreservesNumericText(t *testing.T) {
	op := &OperationPage{
		Method: "POST",
		Path:   "/items/{id}",
		Parameters: []*ParameterInfo{
			{Name: "id", In: "path", Examples: map[string]string{"sample": "9223372036854775807"}},
			{Name: "start", In: "query", SchemaJSON: `{"default":9007199254740993}`},
			{Name: "end", In: "query", SchemaJSON: `{"enum":[9007199254740995]}`},
			{Name: "factor", In: "query", SchemaJSON: `{"example":1.0}`},
			{Name: "scale", In: "query", SchemaJSON: `{"examples":[1e21]}`},
		},
		RequestBody: &RequestBodyInfo{Content: []*MediaTypeInfo{{
			MediaType: "multipart/form-data",
			Examples:  map[string]string{"sample": `{"price":2.50,"id":9223372036854775807,"items":[1e21]}`},
		}}},
	}
	cmd := BuildCurlCommands(op, nil, nil)[0].Command
	assert.Contains(t, cmd, "/items/9223372036854775807?start=9007199254740993&end=9007199254740995&factor=1.0&scale=1e21")
	assert.Contains(t, cmd, "--form-string 'price=2.50'")
	assert.Contains(t, cmd, "--form-string 'id=9223372036854775807'")
	assert.Contains(t, cmd, "--form-string 'items=[1e21]'")

	op.Method = "PATCH"
	op.RequestBody.Content = []*MediaTypeInfo{{MediaType: "application/json-patch+json"}}
	op.Responses = []*ResponseInfo{{StatusCode: "200", Content: []*MediaTypeInfo{{SchemaJSON: `{"properties":{"price":{"example":2.50},"id":{"default":9223372036854775807}}}`}}}}
	cmd = BuildCurlCommands(op, nil, nil)[0].Command
	assert.Contains(t, cmd, `"value":2.50`)
	assert.Contains(t, cmd, `"value":9223372036854775807`)
}

func TestBuildCurlCommandsParameterizedMediaTypes(t *testing.T) {
	for _, tt := range []struct{ mediaType, flag string }{
		{"Application/JSON; charset=utf-8", `-d '{"name":"Ada"}'`},
		{"application/vnd.example+json; version=2", `-d '{"name":"Ada"}'`},
		{"application/xml; charset=utf-8", `--data-raw '<name>Ada</name>'`},
		{"multipart/form-data; charset=utf-8", `--form-string 'name=Ada'`},
		{"application/x-www-form-urlencoded; charset=utf-8", `--data-urlencode 'name=Ada'`},
	} {
		mt := &MediaTypeInfo{MediaType: tt.mediaType, MockJSON: `{"name":"Ada"}`, MockXML: "<name>Ada</name>"}
		body := &RequestBodyInfo{Content: []*MediaTypeInfo{mt}}
		if strings.HasPrefix(tt.mediaType, "Application/JSON") {
			body.Content = []*MediaTypeInfo{{MediaType: "application/xml"}, mt}
		}
		variants := BuildCurlCommands(&OperationPage{Method: "POST", Path: "/entries", RequestBody: body}, nil, nil)
		require.Len(t, variants, 1)
		assert.Contains(t, variants[0].Command, "Content-Type: "+tt.mediaType)
		assert.Contains(t, variants[0].Command, tt.flag)
	}
}
