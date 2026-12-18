{{range $i, $step := .Children}}{{add $i 1}}. **{{$step.Get "title"}}**{{with $step.Inner}}

   {{indent 3 .}}{{end}}

{{end}}
