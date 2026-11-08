{{/* operation: the operation an agent can act on: method, path, summary, the inputs, and a link to its page.md. */ -}}
{{with .Operation}}**Operation `{{.ID}}`:** `{{.Method}} {{.Path}}`{{with .Summary}}. {{.}}{{end}}

{{with .Service}}- API: {{.}}
{{end}}{{if .Parameters}}- Parameters: {{range $i, $p := .Parameters}}{{if $i}}, {{end}}`{{$p.Name}}` ({{$p.In}}{{with $p.Type}}, {{.}}{{end}}{{if $p.Required}}, required{{end}}){{end}}
{{end}}{{with .RequestBody}}- Request body: {{range $i, $media := .MediaTypes}}{{if $i}}, {{end}}`{{$media}}`{{end}}{{if .Required}} (required){{end}}
{{end}}{{if .Responses}}- Responses: {{range $i, $r := .Responses}}{{if $i}}, {{end}}`{{$r.Status}}`{{end}}
{{end}}- Reference: [{{.Method}} {{.Path}}]({{.MarkdownHref}}){{else}}> {{.OperationError}}{{end}}
