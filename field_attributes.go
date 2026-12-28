package form

import (
	"errors"
	"fmt"
	"html/template"
	"slices"
	"strings"

	"github.com/donseba/go-form/v2/types"
)

// A template can give the control of a field attributes of its own, after
// the errors: form_field .Form "amount" .Errors "inputmode" "decimal". They
// are name/value pairs and template.HTMLAttr values, as for form_open.
//
// Precedence:
//
//   - name, type and value come from the model; giving them here is an error.
//   - id replaces the id of the field, also where its label, description and
//     errors refer to it. Info.IDPrefix does not go before it.
//   - class, style and aria-describedby add to what the control has.
//   - Any other attribute replaces the one of the same name; given twice, the
//     last one counts.
//
// They go on every radio button or checkbox of a group of options.

// modelAttributes are the attributes the model sets, with where to set them.
var modelAttributes = map[string]string{
	"name":  "the name tag",
	"type":  "the form tag",
	"value": "the value of the field",
}

// fieldAttributes reads the attributes a template gives form_field for the
// field named name: the id apart, empty when it gives none, and the others.
func fieldAttributes(name string, args []any) (string, []formAttribute, error) {
	given, err := readAttributes(args)
	if err != nil {
		return "", nil, fmt.Errorf("form_field %q: %w", name, err)
	}

	var (
		id    string
		attrs []formAttribute
	)

	for _, attr := range given {
		lower := strings.ToLower(attr.name)

		if source, ok := modelAttributes[lower]; ok {
			return "", nil, fmt.Errorf("form_field %q: the %s attribute comes from the model (%s)", name, attr.name, source)
		}

		if lower != "id" {
			attrs = append(attrs, attr)

			continue
		}

		if attr.value == "" || strings.ContainsFunc(attr.value, func(r rune) bool { return r < 128 && isSpace(byte(r)) }) {
			return "", nil, fmt.Errorf("form_field %q: %q is not an id", name, attr.value)
		}

		id = attr.value
	}

	return id, attrs, nil
}

// addControlAttributes puts attrs on the controls of field in markup, what
// the theme rendered for it. It works on the markup, so that it does for a
// theme with templates of its own too, and replaces an attribute a template
// writes instead of adding a second one, which browsers ignore.
func addControlAttributes(markup template.HTML, field types.FormField, attrs []formAttribute) (template.HTML, error) {
	if len(attrs) == 0 {
		return markup, nil
	}

	var (
		out   strings.Builder
		rest  = string(markup)
		found bool
	)

	for {
		start, end, err := nextTag(rest)
		if err != nil {
			return "", fmt.Errorf("form_field %q: %w", field.Name, err)
		}

		if end == 0 {
			break
		}

		out.WriteString(rest[:start])

		tag := rest[start:end]
		rest = rest[end:]

		element, own, err := controlTag(tag)
		if err != nil {
			return "", fmt.Errorf("form_field %q: %w", field.Name, err)
		}

		if element == "" || !isControlOf(field, own) {
			out.WriteString(tag)

			continue
		}

		found = true

		out.WriteString("<" + element)

		for _, attr := range mergeAttributes(own, attrs) {
			attr.write(&out)
		}

		out.WriteString(">")
	}

	if !found {
		return "", fmt.Errorf("form_field %q: the theme renders no control to give attributes", field.Name)
	}

	out.WriteString(rest)

	//nolint:gosec // The theme's markup, with checked names around escaped values.
	return template.HTML(out.String()), nil
}

// nextTag finds the first opening tag in markup: it is markup[start:end].
// end is 0 when there is none.
func nextTag(markup string) (start, end int, err error) {
	for {
		i := strings.IndexByte(markup[start:], '<')
		if i < 0 {
			return 0, 0, nil
		}

		start += i

		if start+1 < len(markup) && isLetter(markup[start+1]) {
			break
		}

		start++
	}

	var quote byte

	for i := start + 1; i < len(markup); i++ {
		switch c := markup[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return start, i + 1, nil
		}
	}

	return 0, 0, errors.New("the theme renders a tag that does not end")
}

// isLetter reports whether c is an ASCII letter, which a tag starts with.
func isLetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// controlTag is the element of tag, an opening tag, with its attributes when
// it is an input, select or textarea. The element is empty for another tag.
func controlTag(tag string) (string, []formAttribute, error) {
	inner := strings.TrimSuffix(strings.TrimSuffix(tag[1:], ">"), "/")

	end := strings.IndexFunc(inner, func(r rune) bool { return r < 128 && isSpace(byte(r)) })
	if end < 0 {
		return "", nil, nil
	}

	element := inner[:end]

	switch strings.ToLower(element) {
	case "input", "select", "textarea":
		attrs, err := parseAttributes(inner[end:])

		return element, attrs, err
	default:
		return "", nil, nil
	}
}

// isControlOf reports whether attrs are those of a control of field: they
// have its name, and are not of a hidden input a theme renders beside it.
func isControlOf(field types.FormField, attrs []formAttribute) bool {
	named, hidden := false, false

	for _, attr := range attrs {
		switch strings.ToLower(attr.name) {
		case "name":
			named = attr.value == field.Name
		case "type":
			hidden = strings.EqualFold(attr.value, "hidden")
		}
	}

	return named && (!hidden || field.InputType == types.InputFieldTypeHidden)
}

// mergeAttributes are the attributes own of a control with those a template
// gave (attrs) as the precedence above says.
func mergeAttributes(own, attrs []formAttribute) []formAttribute {
	merged := slices.Clone(own)

	for _, attr := range attrs {
		lower := strings.ToLower(attr.name)

		at := slices.IndexFunc(merged, func(a formAttribute) bool { return strings.EqualFold(a.name, lower) })
		if at < 0 {
			merged = append(merged, attr)

			continue
		}

		switch lower {
		case "class", "aria-describedby":
			attr.value = classTokens("", []string{merged[at].value, attr.value})
		case "style":
			attr.value = string(joinStyles([]string{merged[at].value, attr.value}))
		default:
			merged[at] = attr

			continue
		}

		attr.bare = attr.value == ""
		merged[at] = attr
	}

	return merged
}
