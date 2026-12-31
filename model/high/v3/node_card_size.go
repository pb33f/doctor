// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package v3

import (
	"github.com/pb33f/libopenapi/orderedmap"
)

// CardSized is a model that can size its own compact card. Each CardSize
// below lists the rows its card draws, in the card's own words, and is kept
// row for row with the card's template.
type CardSized interface {
	CardSize() (height, width int)
}

// lineCard is a card of one line: every node with no card of its own. Its
// width is the one SizeCompactCards measured for the node's label.
func (f *Foundation) lineCard() card {
	c := card{width: NodeMinWidth, rows: 1}
	if f.Node != nil && f.Node.Width > 0 {
		c.width = float64(f.Node.Width)
	}
	c.changed(f.Changes)
	// the changerator may push changes directly to the Node (not the
	// Foundation) for container nodes like document-level Tags
	if c.rows == 1 && f.Node != nil && len(f.Node.Changes) > 0 {
		c.rows++
	}
	return c
}

// CardSize is the size of a card of one line.
func (f *Foundation) CardSize() (height, width int) {
	c := f.lineCard()
	return c.size()
}

// CardSize keeps the document's own size: the explorer lays its card out itself.
func (d *Document) CardSize() (height, width int) {
	return d.GetSize()
}

// CardSize is the size of the compact card: the title, the API's title and its version.
func (i *Info) CardSize() (height, width int) {
	c := newCard(textWidth("Information", titleCharWidth), true)
	c.rowIf(i.Value.Title != "", textRow(i.Value.Title))
	// the version sits where other rows keep a count.
	c.rowIf(i.Value.Version != "", textRow("Version")+rowGap+countChrome+textRow(i.Value.Version))
	c.extensions(orderedmap.Len(i.Value.Extensions))
	c.changed(i.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the title and the contact's name.
func (c *Contact) CardSize() (height, width int) {
	size := newCard(textWidth("Contact", titleCharWidth), false)
	size.rowIf(c.Value.Name != "", textRow(c.Value.Name))
	size.extensions(orderedmap.Len(c.Value.Extensions))
	size.changed(c.Changes)
	return size.size()
}

// CardSize is the size of the compact card: the title, the licence's name, and its identifier or address.
func (l *License) CardSize() (height, width int) {
	c := newCard(textWidth("License", titleCharWidth), false)
	c.rowIf(l.Value.Name != "", textRow(l.Value.Name))
	// the identifier when there is one, otherwise the address.
	if l.Value.Identifier != "" {
		c.row(textRow(l.Value.Identifier))
	} else if l.Value.URL != "" {
		c.row(textRow(l.Value.URL))
	}
	c.extensions(orderedmap.Len(l.Value.Extensions))
	c.changed(l.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the title with the server's place, its address and its variables.
func (s *Server) CardSize() (height, width int) {
	c := newCard(textWidth("Server ", titleCharWidth)+indexText(s.Index), false)
	c.rowIf(s.Value.URL != "", iconWidth+rowGap+textRow(s.Value.URL))
	c.count("Variables", orderedmap.Len(s.Variables))
	c.extensions(orderedmap.Len(s.Value.Extensions))
	c.changed(s.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the title with the tag's place, and its name.
func (t *Tag) CardSize() (height, width int) {
	c := newCard(textWidth("Tag ", titleCharWidth)+indexText(t.Index), false)
	c.rowIf(t.Value.Name != "", textRow(t.Value.Name))
	c.extensions(orderedmap.Len(t.Value.Extensions))
	c.changed(t.Changes)
	return c.size()
}

// CardSize is the size of the compact card: one line, and its extensions.
func (p *Paths) CardSize() (height, width int) {
	c := p.lineCard()
	c.extensions(orderedmap.Len(p.Value.Extensions))
	return c.size()
}

// CardSize is the size of the compact card: the path, a row for each method, then the path's own parameters and servers.
func (p *PathItem) CardSize() (height, width int) {
	c := newCard(textWidth(p.Key, titleCharWidth), true)
	c.rowIf(p.Get != nil, verbRow("GET", p.Get))
	c.rowIf(p.Post != nil, verbRow("POST", p.Post))
	c.rowIf(p.Put != nil, verbRow("PUT", p.Put))
	c.rowIf(p.Patch != nil, verbRow("PATCH", p.Patch))
	c.rowIf(p.Delete != nil, verbRow("DELETE", p.Delete))
	c.rowIf(p.Options != nil, verbRow("OPTIONS", p.Options))
	c.rowIf(p.Head != nil, verbRow("HEAD", p.Head))
	c.rowIf(p.Trace != nil, verbRow("TRACE", p.Trace))
	c.count("Path Parameters", len(p.Parameters))
	c.count("Path Servers", len(p.Servers))
	c.extensions(orderedmap.Len(p.Value.Extensions))
	c.changed(p.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the method, then a row for each thing the operation has.
func (o *Operation) CardSize() (height, width int) {
	// the title is the method: a block, then the word.
	c := newCard(verbChrome+textWidth(o.PathSegment, verbCharWidth), true)
	c.rowIf(o.Value.OperationId != "", codeRow("ID:", o.Value.OperationId))
	c.count("Callbacks", orderedmap.Len(o.Value.Callbacks))
	c.count("Parameters", len(o.Value.Parameters))
	c.count("Servers", len(o.Value.Servers))
	if responses := o.Value.Responses; responses != nil {
		// the card counts every response, the default among them.
		count := orderedmap.Len(responses.Codes)
		if responses.Default != nil {
			count++
		}
		c.row(countRow("Responses", count))
	}
	c.count("Security Reqs", len(o.Value.Security))
	c.count("Tags", len(o.Value.Tags))
	c.rowIf(o.Value.Deprecated != nil && *o.Value.Deprecated, deprecatedRowWidth)
	c.extensions(orderedmap.Len(o.Value.Extensions))
	c.changed(o.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the name with its place and type, then its name, location and flags.
func (p *Parameter) CardSize() (height, width int) {
	label := p.Key
	if p.Index != nil {
		// a member of an array is named by its parameter, or by where it goes.
		if label = p.Value.Name; label == "" {
			label = p.Value.In
		}
	}
	c := newCard(typedTitle(label, inlineSchemaTypes(p.Value.Schema))+indexText(p.Index), true)
	c.rowIf(p.Value.Name != "", textRow("Name:")+rowGap+textRow(p.Value.Name))
	c.rowIf(p.Value.In != "", textRow("In:")+rowGap+parameterLocationWidth(p.Value.In))
	c.rowIf(p.Value.Required != nil && *p.Value.Required, requiredRowWidth)
	c.rowIf(p.Value.Deprecated, deprecatedRowWidth)
	c.count("Media Types", orderedmap.Len(p.Value.Content))
	c.extensions(orderedmap.Len(p.Value.Extensions))
	c.changed(p.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the title, whether it is required, and its media types.
func (r *RequestBody) CardSize() (height, width int) {
	c := newCard(textWidth("Request Body", titleCharWidth), true)
	c.rowIf(r.Value.Required != nil && *r.Value.Required, requiredRowWidth)
	c.count("Media Types", orderedmap.Len(r.Value.Content))
	c.extensions(orderedmap.Len(r.Value.Extensions))
	c.changed(r.Changes)
	return c.size()
}

// CardSize is the size of the compact card: one line, and its extensions.
func (r *Responses) CardSize() (height, width int) {
	c := r.lineCard()
	c.extensions(orderedmap.Len(r.Value.Extensions))
	return c.size()
}

// CardSize is the size of the compact card: the code or name, then its media types, headers and links.
func (r *Response) CardSize() (height, width int) {
	label := r.Key
	if label == "" {
		label = r.PathSegment
	}
	c := newCard(textWidth(label, titleCharWidth), true)
	c.count("Media Types", orderedmap.Len(r.Value.Content))
	c.count("Headers", orderedmap.Len(r.Value.Headers))
	c.count("Links", orderedmap.Len(r.Value.Links))
	c.extensions(orderedmap.Len(r.Value.Extensions))
	c.changed(r.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the name, its encoding, and a schema written in place.
func (m *MediaType) CardSize() (height, width int) {
	schema := inlineSchema(m.Value.Schema)
	c := newCard(typedTitle(m.Key, schemaTypes(schema)), true)
	c.count("Encoding", orderedmap.Len(m.Value.Encoding))
	if schema != nil {
		// a row introduces the schema, then the schema's own rows follow, indented.
		c.row(textRow("Media Type Schema"))
		c.schemaRows(schema, embeddedIndent)
	}
	c.extensions(orderedmap.Len(m.Value.Extensions))
	c.changed(m.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the name and type, its flags, and its schema.
func (h *Header) CardSize() (height, width int) {
	schema := inlineSchema(h.Value.Schema)
	types := schemaTypes(schema)
	c := newCard(typedTitle(h.Key, types), true)
	c.rowIf(h.Value.Style != "", codeRow("Style:", h.Value.Style))
	c.rowIf(h.Value.Required, requiredRowWidth)
	c.rowIf(h.Value.Deprecated, deprecatedRowWidth)
	c.count("Media Types", orderedmap.Len(h.Value.Content))
	switch {
	case h.Value.Schema == nil:
	case len(types) > 0:
		// a row introduces the schema, then the schema's own rows follow, indented.
		c.row(textRow("Header Schema"))
		c.schemaRows(schema, embeddedIndent)
	default:
		// a reference, or a schema with no type, is one line: an arrow and its name.
		c.row(rowCharWidth + rowGap + headerSchemaSummaryWidth(h.Value.Schema))
	}
	c.extensions(orderedmap.Len(h.Value.Extensions))
	c.changed(h.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the name and type, then the schema's rows.
func (s *Schema) CardSize() (height, width int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	label := s.Name
	if label == "" {
		label = "Schema"
	}
	c := newCard(typedTitle(label, schemaTypes(s.Value)), true)
	c.schemaRows(s.Value, 0)
	if s.PolyType != "" {
		// one of a parent's polymorphic children says so, with its place and the
		// keyword. The card draws this row beside the schema's own polymorphic row.
		c.row(paddedIconWidth + rowGap + textRow("Poly[0] ") + textWidth(s.PolyType, codeCharWidth))
	}
	return c.size()
}

// CardSize is the size of the compact card: the name, then what it links to.
func (l *Link) CardSize() (height, width int) {
	c := newCard(textWidth(l.Key, titleCharWidth), true)
	c.rowIf(l.Value.OperationId != "", codeRow("Operation ID:", l.Value.OperationId))
	c.rowIf(l.Value.OperationRef != "", codeRow("Operation Ref:", l.Value.OperationRef))
	if l.Value.Server != nil {
		c.row(textRow("Server:") + rowGap + textRow(l.Value.Server.URL))
	}
	c.count("Link Parameters", orderedmap.Len(l.Value.Parameters))
	c.extensions(orderedmap.Len(l.Value.Extensions))
	c.changed(l.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the name and its expressions.
func (c *Callback) CardSize() (height, width int) {
	size := newCard(textWidth(c.Key, titleCharWidth), false)
	expressions, extensions := orderedmap.Len(c.Value.Expression), orderedmap.Len(c.Value.Extensions)
	// the card draws this row for a callback that holds anything at all.
	size.rowIf(expressions+extensions > 0, countRow("Expressions", expressions))
	size.extensions(extensions)
	size.changed(c.Changes)
	return size.size()
}

// CardSize is the size of the compact card: the key, the type and the flows.
func (s *SecurityScheme) CardSize() (height, width int) {
	c := newCard(textWidth(s.Key, titleCharWidth), true)
	c.row(textRow(s.Value.Type))
	if s.Value.Flows != nil {
		c.row(textRow("Flows") + rowGap + countBadge(1))
	}
	c.extensions(orderedmap.Len(s.Value.Extensions))
	return c.size()
}

// CardSize is the size of the compact card: the title and the element's name.
func (x *XML) CardSize() (height, width int) {
	c := newCard(textWidth("XML", titleCharWidth), false)
	c.rowIf(x.Value.Name != "", codeRow("Name:", x.Value.Name))
	c.extensions(orderedmap.Len(x.Value.Extensions))
	c.changed(x.Changes)
	return c.size()
}

// CardSize is the size of the compact card: the title and a row for each group.
func (c *Components) CardSize() (height, width int) {
	size := newCard(textWidth("Components", titleCharWidth), true)
	size.count("Schemas", orderedmap.Len(c.Schemas))
	size.count("Parameters", orderedmap.Len(c.Parameters))
	size.count("Responses", orderedmap.Len(c.Responses))
	size.count("Request Bodies", orderedmap.Len(c.RequestBodies))
	size.count("Callbacks", orderedmap.Len(c.Callbacks))
	size.count("Headers", orderedmap.Len(c.Headers))
	size.count("Links", orderedmap.Len(c.Links))
	size.count("Security Schemes", orderedmap.Len(c.SecuritySchemes))
	size.count("Examples", orderedmap.Len(c.Examples))
	size.count("Path Items", orderedmap.Len(c.PathItems))
	size.extensions(orderedmap.Len(c.Value.Extensions))
	size.changed(c.Changes)
	return size.size()
}
