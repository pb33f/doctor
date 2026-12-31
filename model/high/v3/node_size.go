// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package v3

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pb33f/libopenapi/datamodel/high/base"
	"github.com/pb33f/libopenapi/orderedmap"
)

// Sizes for the compact card style, applied by SizeCompactCards.
//
// An explorer draws every graph node as a card at exactly the width and height
// the walk gives it, so a size is worked out from what the card shows: a title
// row, then one row for each thing the object has. The numbers below are the
// compact card's own measurements. Its face is monospaced and every glyph
// advances 0.6 of the font size, so a string's width is its rune count times
// the advance for the size it is drawn at.
//
// The classic cards are drawn in a larger face with other paddings. Their
// sizes stay with each model's GetSize and with calculateGraphNodeWidth.
const (
	// NodeMinWidth and NodeMaxWidth bound every card. A label too long for the
	// widest card is truncated by the card itself.
	NodeMinWidth = 120
	NodeMaxWidth = 480

	// siblingWidthTolerance is how far apart two cards of one type under one
	// parent may be and still be drawn at the same width: about six characters.
	siblingWidthTolerance = 48

	titleCharWidth = 7.8  // title of a card with rows: 13px
	rowCharWidth   = 7.5  // text in a row: 12.5px
	codeCharWidth  = 6.9  // a type or an identifier: 11.5px
	verbCharWidth  = 7.59 // a method: 11.5px, tracked by 0.06em
	statCharWidth  = 7.2  // a number beside a method: 12px
	lineCharWidth  = 8.64 // title of a card of one line: 14.4px

	cardBorder   = 2.0 // left and right
	iconWidth    = 16.0
	controlWidth = 18.0 // the square that opens and closes a card's dependents
	rowGap       = 7.0
	titleGap     = 8.0

	// A title row: border, padding, icon, gap, text, and the room the control
	// takes at the right. The room is kept whether or not the card has
	// dependents, so cards of one type with one label are one width.
	titleChrome = cardBorder + 9 + iconWidth + titleGap + titleGap + controlWidth + 3
	// A title row of a card that never draws the control.
	plainTitleChrome = cardBorder + 9 + iconWidth + titleGap + 9
	// A row under the title: border and padding.
	rowChrome = cardBorder + 10 + 9
	// A count at the end of a row: its padding and border around the digits.
	countChrome = 10.0
	// A schema drawn inside another card is indented by a margin and a rule.
	embeddedIndent = 22.0
	// The icon of a schema's polymorphic and example rows carries 3px of padding.
	paddedIconWidth = iconWidth + 3
	// A method is a 6px block, a gap, then the word.
	verbChrome = 6 + rowGap
	// A parameter's location is an icon, a space, then the word.
	locationChrome = 26.0

	// A card of one line: border, a 30px icon, gaps, then the control and its margins.
	lineChrome = cardBorder + 30 + 4 + 4 + 6 + controlWidth + 3.5
	// The count of a card of one line: a gap, the badge and its margin.
	lineCountChrome = 4 + countChrome + 4

	requiredRowWidth   = 12.5 + 1 + rowGap + 8*rowCharWidth  // asterisk, "Required"
	deprecatedRowWidth = 12.5 + 1 + rowGap + 10*rowCharWidth // warning sign, "Deprecated"
)

// card collects the rows of one card: how many there are and how wide the
// widest is.
type card struct {
	width float64
	rows  int
}

// newCard starts a card with its title row. control says whether the card's
// title carries the open and close control.
func newCard(titleText float64, control bool) card {
	chrome := plainTitleChrome
	if control {
		chrome = titleChrome
	}
	return card{width: titleText + chrome, rows: 1}
}

// row adds a row whose content, between the paddings, is content wide.
func (c *card) row(content float64) {
	c.rows++
	if w := content + rowChrome; w > c.width {
		c.width = w
	}
}

// rowIf adds a row when the card draws it.
func (c *card) rowIf(drawn bool, content float64) {
	if drawn {
		c.row(content)
	}
}

// count adds a row of an icon, a name and a count, when there is anything to count.
func (c *card) count(name string, count int) {
	c.rowIf(count > 0, countRow(name, count))
}

// extensions adds the row every card draws when its object has extensions.
func (c *card) extensions(count int) {
	c.count("Extensions", count)
}

// changed adds the row the walk has always kept for a card with changes.
func (c *card) changed(changes []*NodeChange) {
	for _, change := range changes {
		if len(change.GetPropertyChanges()) > 0 {
			c.rows++
			return
		}
	}
}

// size returns the card's height in whole rows and its width within the bounds.
func (c *card) size() (height, width int) {
	return c.rows * HEIGHT, clampNodeWidth(c.width)
}

func clampNodeWidth(width float64) int {
	w := int(math.Ceil(width))
	if w < NodeMinWidth {
		return NodeMinWidth
	}
	if w > NodeMaxWidth {
		return NodeMaxWidth
	}
	return w
}

// textWidth is the width of s drawn with the given advance.
func textWidth(s string, advance float64) float64 {
	return float64(utf8.RuneCountInString(s)) * advance
}

// digits is how many characters n takes when the card prints it, with a
// separator between each group of three digits.
func digits(n int) int {
	if n < 0 {
		n = -n
	}
	count := 1
	for n >= 10 {
		n /= 10
		count++
	}
	return count + (count-1)/3
}

// indexText is the width of the "[n]" a card adds to its title for a member of
// an array. Nothing is added for a member of a map.
func indexText(index *int) float64 {
	if index == nil || *index < 0 {
		return 0
	}
	return float64(digits(*index)+2) * titleCharWidth
}

// typedTitle is the width of a title followed by the types of its schema, each
// a word in the smaller face.
func typedTitle(label string, types []string) float64 {
	width := textWidth(label, titleCharWidth)
	for _, t := range types {
		width += titleCharWidth + textWidth(t, codeCharWidth)
	}
	return width
}

// schemaTypes returns a schema's types, or none when there is no schema.
func schemaTypes(schema *base.Schema) []string {
	if schema == nil {
		return nil
	}
	return schema.Type
}

// inlineSchemaTypes returns the types of a schema written in place.
func inlineSchemaTypes(proxy *base.SchemaProxy) []string {
	return schemaTypes(inlineSchema(proxy))
}

// inlineSchema returns the schema a card describes in place. A reference is
// drawn as its own card, so it gives nothing here.
func inlineSchema(proxy *base.SchemaProxy) *base.Schema {
	if proxy == nil || proxy.IsReference() {
		return nil
	}
	return proxy.Schema()
}

// countBadge is a count at the right of a row.
func countBadge(count int) float64 {
	return countChrome + float64(digits(count))*rowCharWidth
}

// textRow is a row of plain text.
func textRow(text string) float64 {
	return textWidth(text, rowCharWidth)
}

// countRow is a row of an icon, a name and a count.
func countRow(name string, count int) float64 {
	return iconWidth + rowGap + textWidth(name, rowCharWidth) + rowGap + countBadge(count)
}

// codeRow is a row of a name followed by an identifier in the smaller face.
func codeRow(name, code string) float64 {
	return textWidth(name, rowCharWidth) + rowGap + textWidth(code, codeCharWidth)
}

// lineNodeWidth is the width of a card of one line: an icon, the label, a
// count when the node is an array or a counted map, and the control.
func lineNodeWidth(label string, counted bool, count int) int {
	width := lineChrome + textWidth(label, lineCharWidth)
	if counted {
		width += lineCountChrome + float64(digits(count))*rowCharWidth
	}
	return clampNodeWidth(width)
}

// schemaRows adds the rows a schema draws under its title. A schema drawn
// inside another card draws the same rows, indented.
func (c *card) schemaRows(schema *base.Schema, indent float64) {
	if schema == nil {
		return
	}
	if schema.Title != "" {
		c.row(indent + textRow(schema.Title))
	}

	if schema.Properties != nil && schema.Properties.Len() > 0 {
		width := textRow("Properties") + rowGap + countBadge(schema.Properties.Len())
		if required := len(schema.Required); required > 0 {
			// "*n" in a badge with no border
			width += rowGap + 8 + float64(digits(required)+1)*rowCharWidth
		}
		c.row(indent + width)
	}

	if polyCount := len(schema.AnyOf) + len(schema.OneOf) + len(schema.AllOf); polyCount > 0 {
		width := paddedIconWidth + rowGap + textRow("Polymorphic") + rowGap + countBadge(polyCount)
		for _, keyword := range [][]*base.SchemaProxy{schema.AnyOf, schema.OneOf, schema.AllOf} {
			if len(keyword) > 0 {
				width += rowCharWidth + textWidth("anyOf", codeCharWidth) // a space, then the keyword: all three are as long
			}
		}
		c.row(indent + width)
	}

	if schemaExampleRow(schema) {
		// the row counts the examples or says there are none, which is the wider.
		c.row(indent + paddedIconWidth + rowGap + textRow("No Examples"))
	}

	if count := orderedmap.Len(schema.Extensions); count > 0 {
		c.row(indent + countRow("Extensions", count))
	}
}

// schemaExampleRow reports whether a schema draws its examples row. The row
// counts the schema's own examples. Without any, it says "No Examples" unless
// every property, or every polymorphic child, has an example or needs none.
func schemaExampleRow(schema *base.Schema) bool {
	if len(schema.Examples) > 0 || schema.Example != nil {
		return true
	}
	if schema.Properties != nil && schema.Properties.Len() > 0 {
		covered := true
		for property := range schema.Properties.ValuesFromOldest() {
			if !exampleCovered(property) {
				covered = false
				break
			}
		}
		if covered {
			return false
		}
	}
	// read the three lists in place: joining them could write into the
	// backing array of a list libopenapi shares.
	polyCount := 0
	for _, children := range [][]*base.SchemaProxy{schema.AllOf, schema.AnyOf, schema.OneOf} {
		for _, child := range children {
			if !exampleCovered(child) {
				return true
			}
			polyCount++
		}
	}
	return polyCount == 0
}

// exampleCovered reports whether a property or polymorphic child has an
// example or needs none: an enum, a boolean and a default all speak for
// themselves. The card reads the child as it is written, so a reference never
// counts, whatever the schema it points to holds.
func exampleCovered(proxy *base.SchemaProxy) bool {
	if proxy == nil || proxy.IsReference() {
		return false
	}
	schema := proxy.Schema()
	if schema == nil {
		return false
	}
	if len(schema.Enum) > 0 || schema.Default != nil || (len(schema.Type) == 1 && schema.Type[0] == "boolean") {
		return true
	}
	return schema.Example != nil || len(schema.Examples) > 0
}

// SizeCompactCards gives every node of a walked graph the size of its
// compact card, then aligns the widths of siblings. A node whose model draws
// a card with rows is sized by that model. Every other node is one line: it
// takes the width of its label and keeps the height the walk gave it.
func SizeCompactCards(nodes []*Node) {
	for _, node := range nodes {
		if node == nil {
			continue
		}
		node.compact = true
		node.Width = lineNodeWidth(node.Label, node.IsArray || node.PropertyCount > 0, node.ArrayValues+node.PropertyCount)
		// a container node borrows the model it sits in. Only a model's own node takes its size.
		if model, ok := node.DrInstance.(Foundational); ok && model.GetNode() == node {
			if sized, ok := node.DrInstance.(CardSized); ok {
				node.Height, node.Width = sized.CardSize()
			}
		}
	}
	var siblings []*Node
	for _, node := range nodes {
		if node != nil {
			siblings = alignSiblingWidths(node.Children, siblings)
		}
	}
}

// SizeOf returns the size of a model's card in the style this node was sized
// in: its compact card after SizeCompactCards, its classic card otherwise.
// Code that sizes a node again, as the changerator does when it adds a change,
// asks here so that a compact graph stays compact.
func (n *Node) SizeOf(model HasSize) (height, width int) {
	if n.compact {
		if sized, ok := model.(CardSized); ok {
			return sized.CardSize()
		}
	}
	return model.GetSize()
}

// alignSiblingWidths gives cards of one type under one parent the same width
// when their own widths are close, so a column of them shares a right edge.
// The widest card leads; each narrower card within the tolerance takes its
// width, and the first card beyond it leads the next group. scratch is reused
// between calls and returned.
func alignSiblingWidths(children []*Node, scratch []*Node) []*Node {
	scratch = scratch[:0]
	if len(children) < 2 {
		return scratch
	}
	for _, child := range children {
		if child != nil {
			scratch = append(scratch, child)
		}
	}
	slices.SortFunc(scratch, func(a, b *Node) int {
		if byType := strings.Compare(a.Type, b.Type); byType != 0 {
			return byType
		}
		return b.Width - a.Width
	})
	var lead *Node
	for _, node := range scratch {
		if lead == nil || node.Type != lead.Type || lead.Width-node.Width > siblingWidthTolerance {
			lead = node
			continue
		}
		node.Width = lead.Width
	}
	return scratch
}

// verbRow is a path item's row for one operation: the method, then an icon and
// a number for each of its parameters, responses and servers.
func verbRow(verb string, op *Operation) float64 {
	width := verbChrome + textWidth(verb, verbCharWidth)
	if op == nil || op.Value == nil {
		return width
	}
	stat := func(count int) {
		if count > 0 {
			width += rowGap + iconWidth + 4 + float64(digits(count))*statCharWidth
		}
	}
	stat(len(op.Value.Parameters))
	if op.Value.Responses != nil {
		stat(orderedmap.Len(op.Value.Responses.Codes))
	}
	stat(len(op.Value.Servers))
	return width
}

// parameterLocationWidth is the width of the words a card uses for where a
// parameter goes.
func parameterLocationWidth(in string) float64 {
	switch in {
	case "query":
		return locationChrome + textRow("QUERY STRING")
	case "header", "cookie":
		return locationChrome + textRow("HEADER") // "COOKIE" is as long
	case "path":
		return locationChrome + textRow("Path")
	}
	return 0
}

// headerSchemaSummaryWidth is the width of the one line a header card gives a
// schema it does not draw in place: the name of the referenced schema, or the
// keyword the schema is made of with its count in brackets, as in "allOf (2)".
func headerSchemaSummaryWidth(proxy *base.SchemaProxy) float64 {
	if proxy.IsReference() {
		return textRow(strings.TrimPrefix(proxy.GetReference(), "#/components/schemas/"))
	}
	if schema := proxy.Schema(); schema != nil {
		for _, keyword := range [][]*base.SchemaProxy{schema.AllOf, schema.OneOf, schema.AnyOf} {
			if len(keyword) > 0 {
				return float64(8+digits(len(keyword))) * rowCharWidth
			}
		}
	}
	return textRow("Header Schema")
}
