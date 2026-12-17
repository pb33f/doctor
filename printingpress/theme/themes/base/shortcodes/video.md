{{- $src := or (.Get "src") (.Get "video") -}}
{{- $youtube := .VideoID "youtube" -}}
{{- $vimeo := .VideoID "vimeo" -}}
{{- if or $src $youtube $vimeo -}}
[Video{{with .Get "title"}}: {{$.MarkdownLabel .}}{{end}}{{with .Get "seconds"}} ({{$.MarkdownLabel .}} seconds){{end}}]({{if $youtube}}https://www.youtube.com/watch?v={{$youtube}}{{else if $vimeo}}https://vimeo.com/{{$vimeo}}{{else}}{{.MarkdownDestination $src}}{{end}})
{{- end -}}
