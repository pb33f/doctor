{{range .Children}}- {{if .Has "href"}}[{{.Get "title"}}]({{.Get "href"}}){{else}}**{{.Get "title"}}**{{end}}{{with .Inner}}: {{indent 2 .}}{{end}}{{with .Get "command"}} `{{.}}`{{end}}
{{end}}
