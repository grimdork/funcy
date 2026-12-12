package funcy

import (
	"bytes"
	"html/template"
	"path"
	"strings"

	ll "github.com/grimdork/loglines"
)

const errorTemplate = `<!DOCTYPE html>
<html>

<head>
	<title>Template error</title>
</head>

<body>
	<script>
		setTimeout(function() {
			window.location.href = "/";
		}, 3000);
	</script>

	<h1>Template error</h1>
	<p>There was an error loading the template.</p>
	<p>You will be redirected to the index page.</p>
</body>

</html>
`

func templateName(fn string) string {
	base := path.Base(fn)
	return strings.TrimSuffix(base, path.Ext(base))
}

// LoadTemplate fetches, parses, and executes a single HTML template from S3 storage.
func (cl *Client) LoadTemplate(fn string, data any) []byte {
	raw, err := cl.GetFile(fn)
	if err != nil {
		return []byte(errorTemplate)
	}

	tpl, err := template.New(templateName(fn)).Parse(string(raw))
	if err != nil {
		ll.Err("Error parsing template '%s': %s", fn, err.Error())
		return []byte(errorTemplate)
	}

	var buf bytes.Buffer
	err = tpl.Execute(&buf, data)
	if err != nil {
		ll.Err("Error executing template '%s': %s", fn, err.Error())
		return []byte(errorTemplate)
	}

	return buf.Bytes()
}

// LoadTemplates fetches, parses into a shared template set, and executes multiple HTML templates from S3 storage in order.
func (cl *Client) LoadTemplates(files []string, data any) []byte {
	if len(files) == 0 {
		return []byte(errorTemplate)
	}

	root := template.New("")
	names := make([]string, 0, len(files))
	for _, fn := range files {
		raw, err := cl.GetFile(fn)
		if err != nil {
			return []byte(errorTemplate)
		}

		name := templateName(fn)
		if _, err = root.New(name).Parse(string(raw)); err != nil {
			ll.Err("Error parsing template '%s': %s", fn, err.Error())
			return []byte(errorTemplate)
		}
		names = append(names, name)
	}

	var buf bytes.Buffer
	for _, name := range names {
		if err := root.ExecuteTemplate(&buf, name, data); err != nil {
			ll.Err("Error executing template '%s': %s", name, err.Error())
			return []byte(errorTemplate)
		}
	}

	return buf.Bytes()
}
