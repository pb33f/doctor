// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package diagramatron

import (
	"strings"

	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
)

// componentIdentity names the shared responses and request bodies of a document.
//
// A response reached through $ref is a different Doctor object at every place
// it is used, but all of them are built from the YAML node of the component.
// That node is the identity: every use gets the class ID of the component, so
// the class is drawn once and every relation to it finds it.
type componentIdentity struct {
	responses     map[*yaml.Node]string
	requestBodies map[*yaml.Node]string
	// taken holds the class IDs component schemas own, so a response or
	// request body with the same name does not land on a schema's class.
	taken map[string]struct{}
}

// components gives the component identity of the document, built on first use.
func (mt *MermaidTardis) components() *componentIdentity {
	if mt.componentIDs != nil {
		return mt.componentIDs
	}
	ci := &componentIdentity{
		responses:     make(map[*yaml.Node]string),
		requestBodies: make(map[*yaml.Node]string),
		taken:         make(map[string]struct{}),
	}
	mt.componentIDs = ci
	if mt.document == nil || mt.document.Components == nil {
		return ci
	}
	comp := mt.document.Components
	if comp.Schemas != nil {
		for pair := comp.Schemas.First(); pair != nil; pair = pair.Next() {
			ci.taken[sanitizeID(pair.Key())] = struct{}{}
		}
	}
	if comp.Responses != nil {
		for pair := comp.Responses.First(); pair != nil; pair = pair.Next() {
			// a component that only points at another shares its node: the first name stands
			if node := responseRootNode(pair.Value()); node != nil && ci.responses[node] == "" {
				ci.responses[node] = ci.claim(pair.Key(), "response")
			}
		}
	}
	if comp.RequestBodies != nil {
		for pair := comp.RequestBodies.First(); pair != nil; pair = pair.Next() {
			if node := requestBodyRootNode(pair.Value()); node != nil && ci.requestBodies[node] == "" {
				ci.requestBodies[node] = ci.claim(pair.Key(), "requestBody")
			}
		}
	}
	return ci
}

// claim gives a component its class ID: its name, or its name and kind when
// another component already owns the name.
func (ci *componentIdentity) claim(name, kind string) string {
	id := name
	if _, used := ci.taken[sanitizeID(id)]; used {
		id = name + "_" + kind
	}
	ci.taken[sanitizeID(id)] = struct{}{}
	return id
}

// sharedResponseID is the class ID of the component a response is, or "".
func (mt *MermaidTardis) sharedResponseID(response *v3.Response) string {
	node := responseRootNode(response)
	if node == nil {
		return ""
	}
	return mt.components().responses[node]
}

// sharedRequestBodyID is the class ID of the component a request body is, or "".
func (mt *MermaidTardis) sharedRequestBodyID(requestBody *v3.RequestBody) string {
	node := requestBodyRootNode(requestBody)
	if node == nil {
		return ""
	}
	return mt.components().requestBodies[node]
}

func responseRootNode(response *v3.Response) *yaml.Node {
	if response == nil || response.Value == nil {
		return nil
	}
	if low := response.Value.GoLow(); low != nil {
		return low.RootNode
	}
	return nil
}

func requestBodyRootNode(requestBody *v3.RequestBody) *yaml.Node {
	if requestBody == nil || requestBody.Value == nil {
		return nil
	}
	if low := requestBody.Value.GoLow(); low != nil {
		return low.RootNode
	}
	return nil
}

// schemaClassID is the one place a schema gets its class ID, asked for by
// proxy or by schema, so a relation always names the class that is drawn.
// It gives "" when the schema has no name of its own and takes one from its path.
func (mt *MermaidTardis) schemaClassID(proxy *v3.SchemaProxy, schema *v3.Schema) string {
	// a schema defined in components keeps its component name, even when the
	// definition is only a reference to another component
	if name := componentSchemaName(proxy); name != "" {
		return name
	}

	// a reference is named after what it points at, never after where it is used
	if refPath := schemaReference(proxy); refPath != "" {
		if mt.externalRefHandler.IsExternal(refPath) {
			return refPath
		}
		return ExtractSchemaNameFromReference(refPath)
	}
	if schema == nil {
		return ""
	}

	// a schema written inline under a response or request body of an operation
	if semanticName := mt.generateSemanticSchemaName(schema); semanticName != "" {
		return semanticName
	}

	// title names an inline schema (important for inline composition members)
	if schema.Value != nil && schema.Value.Title != "" {
		return sanitizeID(schema.Value.Title)
	}

	// an inline schema of a parameter, header or shared component is named after its owner
	if ownerID := mt.schemaOwnerID(proxy); ownerID != "" {
		return ownerID + "_schema"
	}

	return schema.Name
}

// componentSchemaName is the key of a schema defined directly in components, or "".
func componentSchemaName(proxy *v3.SchemaProxy) string {
	if proxy == nil {
		return ""
	}
	if _, ok := proxy.Parent.(*v3.Components); ok {
		return proxy.Key
	}
	return ""
}

// schemaReference is the $ref of a proxy, or "" when the schema is written in place.
func schemaReference(proxy *v3.SchemaProxy) string {
	if proxy == nil || proxy.Value == nil || !proxy.Value.IsReference() {
		return ""
	}
	return proxy.Value.GetReference()
}

// schemaOwnerID is the class ID of the parameter, header, shared response or
// shared request body an inline schema belongs to, or "" when it has none.
// Those owners keep one class ID wherever they are used, so the schema does too.
func (mt *MermaidTardis) schemaOwnerID(proxy *v3.SchemaProxy) string {
	if proxy == nil {
		return ""
	}
	switch owner := proxy.Parent.(type) {
	case *v3.Parameter, *v3.Header:
		return mt.getClassID(owner)
	case *v3.MediaType:
		switch holder := owner.Parent.(type) {
		case *v3.Response:
			return mt.sharedResponseID(holder)
		case *v3.RequestBody:
			return mt.sharedRequestBodyID(holder)
		}
	}
	return ""
}

// drawnSchemaClassID is the ID of the class drawn for a schema, or "" when none was.
// A oneOf or anyOf with a single member draws no class of its own, only its
// member, so the member's class stands for it.
func (mt *MermaidTardis) drawnSchemaClassID(proxy *v3.SchemaProxy) string {
	// a wrapper of a wrapper is rare; the limit only stops a malformed model looping
	for depth := 0; proxy != nil && depth < 8; depth++ {
		if id := mt.getClassID(proxy); mt.diagram.HasClass(sanitizeID(id)) {
			return id
		}
		if proxy.Schema == nil {
			return ""
		}
		v3.EnsureSchemaChildrenForRead(proxy.Schema)
		oneOf, anyOf := proxy.Schema.OneOfForRead(), proxy.Schema.AnyOfForRead()
		switch {
		case len(oneOf) == 1 && len(anyOf) == 0:
			proxy = oneOf[0]
		case len(anyOf) == 1 && len(oneOf) == 0:
			proxy = anyOf[0]
		default:
			return ""
		}
	}
	return ""
}

// relationLabel makes a media type safe to use as a relation label: Mermaid
// ends a label at ";", so parameters such as "; charset=utf-8" are dropped.
func relationLabel(mediaType string) string {
	if cut := strings.IndexByte(mediaType, ';'); cut >= 0 {
		mediaType = mediaType[:cut]
	}
	return strings.TrimSpace(mediaType)
}

// linkSchema adds a relation from a class to the class of a schema, when that
// class was drawn. A schema that draws no class of its own gets no relation.
func (mt *MermaidTardis) linkSchema(sourceID string, proxy *v3.SchemaProxy, relation RelationType, label string) {
	targetID := mt.drawnSchemaClassID(proxy)
	if targetID == "" {
		return
	}
	mt.diagram.AddRelationship(&MermaidRelationship{
		Source: sourceID,
		Target: targetID,
		Type:   relation,
		Label:  label,
	})
}
