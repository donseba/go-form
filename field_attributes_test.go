package form

import (
	"bytes"
	"html/template"
	"regexp"
	"strings"
	"testing"

	"github.com/donseba/go-form/v2/types"
)

type fieldAttributesInput struct {
	Amount  string   `form:"input,text" name:"amount" label:"Amount" description:"In euros" placeholder:"0.00" class:"wide"`
	Note    string   `form:"textarea" name:"note" label:"Note"`
	Country string   `form:"dropdown" name:"country" label:"Country" values:"nl:Netherlands;it:Italy"`
	Agree   bool     `form:"checkbox" name:"agree" label:"I agree"`
	Size    string   `form:"radios" name:"size" label:"Size" values:"s:Small;l:Large"`
	Days    []string `form:"multicheckbox" name:"days" label:"Days" values:"mo:Monday;tu:Tuesday"`
	Volume  int      `form:"input,range" name:"volume" label:"Volume"`
	Token   string   `form:"input,hidden" name:"token"`
	Price   string   `form:"input,text" name:"price" label:"Price" group:"<input name='price' class='other'>"`
	Address struct {
		City string `form:"input,text" name:"city" label:"City"`
	} `name:"address" legend:"Address"`
}

var controlTags = regexp.MustCompile(`<(?:input|select|textarea)(?:[^>"]|"[^"]*")*>`)

// controlsOf are the opening tags of the controls in markup, with their
// white space collapsed.
func controlsOf(markup template.HTML) []string {
	tags := controlTags.FindAllString(string(markup), -1)
	for i, tag := range tags {
		tags[i] = strings.Join(strings.Fields(tag), " ")
	}

	return tags
}

func TestFormFieldAttributes(t *testing.T) {
	f := NewForm()
	f.SetTheme("plain")

	for _, name := range []string{"amount", "note", "country", "agree", "size", "days", "volume", "token", "address.city"} {
		t.Run(name, func(t *testing.T) {
			model := fieldAttributesInput{Note: `<input name="note">`, Size: "l", Days: []string{"tu"}}

			before, err := f.formField(model, name, nil)
			if err != nil {
				t.Fatal(err)
			}

			after, err := f.formField(model, name, nil, "inputmode", "decimal", "data-x", `a"b<c>`)
			if err != nil {
				t.Fatal(err)
			}

			was, is := controlsOf(before), controlsOf(after)
			if len(is) == 0 || len(is) != len(was) {
				t.Fatalf("%d controls became %d:\n%s", len(was), len(is), after)
			}

			for i, tag := range is {
				// What the control had stays, in its place.
				want := strings.TrimRight(was[i], " >") + ` inputmode="decimal" data-x="a&#34;b&lt;c&gt;">`
				if tag != want {
					t.Errorf("control %d\n got %s\nwant %s", i, tag, want)
				}
			}

			// Nothing outside the controls changes.
			if a, b := controlTags.ReplaceAllString(string(before), "·"), controlTags.ReplaceAllString(string(after), "·"); a != b {
				t.Errorf("the markup around the control changed\n got %s\nwant %s", b, a)
			}
		})
	}
}

func TestFormFieldAttributesPrecedence(t *testing.T) {
	f := NewForm()
	f.SetTheme("plain")

	errs := FieldErrors{FieldValidationError{Field: "amount", Err: "Too low"}}

	got, err := f.formField(fieldAttributesInput{Amount: "5"}, "amount", errs,
		"PLACEHOLDER", "10%", "class", "wide big", "style", "color:red", "aria-describedby", "total",
		"size", 4, "size", 6, nil, "autofocus", nil,
		template.HTMLAttr(`hx-get='/total' onchange="go('a')"`))
	if err != nil {
		t.Fatal(err)
	}

	tag := controlsOf(got)[0]

	for _, want := range []string{
		` value="5"`, ` PLACEHOLDER="10%"`, ` class="wide big"`, `color:red"`,
		` size="6"`, ` autofocus `, ` hx-get="/total"`, ` onchange="go(&#39;a&#39;)"`, `amount_error_0 total"`,
	} {
		if !strings.Contains(tag, want) {
			t.Errorf("%s misses %s", tag, want)
		}
	}

	attrs, err := parseAttributes(strings.TrimSuffix(strings.TrimPrefix(tag, "<input"), ">"))
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for _, attr := range attrs {
		name := strings.ToLower(attr.name)
		if seen[name] {
			t.Errorf("%s twice in %s", name, tag)
		}

		seen[name] = true
	}

	// A class without a value takes nothing away.
	got, err = f.formField(fieldAttributesInput{}, "amount", nil, "class", nil)
	if err != nil {
		t.Fatal(err)
	}

	if tag := controlsOf(got)[0]; !strings.Contains(tag, ` class="wide"`) {
		t.Errorf("the class is gone: %s", tag)
	}
}

func TestFormFieldID(t *testing.T) {
	f := NewForm()
	f.SetTheme("plain")

	model := WithInfo(fieldAttributesInput{}, Info{IDPrefix: "order"})
	errs := FieldErrors{FieldValidationError{Field: "amount", Err: "Too low"}}

	got, err := f.formField(model, "amount", errs, "id", "total")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`id="total"`, `for="total"`, `id="total_label"`, `id="total_error_0"`, `name="amount"`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("misses %s:\n%s", want, got)
		}
	}

	if strings.Contains(string(got), `"order-`) {
		t.Errorf("the prefix is before an id of the template's own:\n%s", got)
	}

	got, err = f.formField(model, "size", nil, "id", "shirt")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`id="shirt_0"`, `id="shirt_1"`, `for="shirt_1"`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("misses %s:\n%s", want, got)
		}
	}
}

// The text beside a control (GroupBefore) is the application's own markup.
func TestFormFieldAttributesLeaveInputGroup(t *testing.T) {
	f := NewForm()
	f.SetTheme("plain")

	got, err := f.formField(fieldAttributesInput{}, "price", nil, "inputmode", "decimal")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(got), `<input name='price' class='other'>`) || strings.Count(string(got), "inputmode") != 1 {
		t.Errorf("the input group changed:\n%s", got)
	}
}

func TestFormFieldRefusesAttributes(t *testing.T) {
	f := NewForm()
	f.SetTheme("plain")

	tests := []struct {
		name  string
		field string
		attrs []any
		want  string
	}{
		{"name", "amount", []any{"name", "other"}, "the name tag"},
		{"type", "amount", []any{"Type", "tel"}, "the form tag"},
		{"value", "amount", []any{template.HTMLAttr(`value="1"`)}, "the value of the field"},
		{"event handler", "amount", []any{"onclick", "go()"}, "template.HTMLAttr"},
		{"no name", "amount", []any{"a b", "c"}, "not an attribute name"},
		{"no value", "amount", []any{"inputmode"}, "has no value"},
		{"no pair", "amount", []any{4}, "got int"},
		{"empty id", "amount", []any{"id", ""}, "not an id"},
		{"id with a space", "amount", []any{"id", "a b"}, "not an id"},
		{"group", "address", []any{"inputmode", "decimal"}, "a group has no control"},
		{"id of a group", "address", []any{"id", "a"}, "a group has no control"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.formField(fieldAttributesInput{}, tt.field, nil, tt.attrs...)
			if err == nil {
				t.Fatalf("no error, but %s", got)
			}

			if !strings.Contains(err.Error(), tt.want) || !strings.HasPrefix(err.Error(), `form_field "`+tt.field+`": `) {
				t.Errorf("got %q, want form_field and %q", err, tt.want)
			}
		})
	}
}

func TestFormFieldAttributesInTemplate(t *testing.T) {
	f := NewForm()
	f.SetTheme("plain")

	page := template.Must(template.New("page").Funcs(f.FuncMap()).Parse(
		`{{ form_field .Form "amount" .Errors "inputmode" "decimal" }}` +
			`{{ form_field_localized .Loc .Form "note" .Errors "rows" 9 }}`))

	var out bytes.Buffer

	err := page.Execute(&out, map[string]any{
		"Form": fieldAttributesInput{}, "Errors": FieldErrors(nil), "Loc": &DefaultLocalizer{},
	})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), ` inputmode="decimal"`) || strings.Count(out.String(), `rows="`) != 1 || !strings.Contains(out.String(), ` rows="9"`) {
		t.Errorf("the attributes are not in the page:\n%s", out.String())
	}

	field, err := f.Field(nil, fieldAttributesInput{}, "amount", nil, "inputmode", "decimal")
	if err != nil || !strings.HasPrefix(out.String(), string(field)) {
		t.Errorf("Field renders something else (%v):\n%s", err, field)
	}
}

// Templates of a theme's own may write their controls in another way.
func TestAddControlAttributesOwnTheme(t *testing.T) {
	attrs := []formAttribute{{name: "inputmode", value: "decimal"}}
	field := types.FormField{Name: "amount"}

	tests := []struct {
		name, markup, want string
	}{
		{"unquoted", `<INPUT name=amount required>`, `<INPUT name="amount" required inputmode="decimal">`},
		{"void with a slash", `<br/><input name='amount' />`, `<br/><input name="amount" inputmode="decimal">`},
		{"tag in a value", `<p title="<input name='amount'>">1 < 2</p><input name="amount">`, `<p title="<input name='amount'>">1 < 2</p><input name="amount" inputmode="decimal">`},
		{"hidden input beside it", `<input type="hidden" name="amount" value="0"><input name="amount">`, `<input type="hidden" name="amount" value="0"><input name="amount" inputmode="decimal">`},
		{"other control", `<input name="other"><input name="amount">`, `<input name="other"><input name="amount" inputmode="decimal">`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := addControlAttributes(template.HTML(tt.markup), field, attrs)
			if err != nil || string(got) != tt.want {
				t.Errorf("%v\n got %s\nwant %s", err, got, tt.want)
			}
		})
	}

	for name, markup := range map[string]string{
		"no control":      `<input>text`,
		"unfinished tag":  `<input name="amount"`,
		"unreadable tag":  `<input ="amount">`,
		"no markup":       ``,
		"end of a string": `<`,
	} {
		if got, err := addControlAttributes(template.HTML(markup), field, attrs); err == nil {
			t.Errorf("%s: no error, but %s", name, got)
		}
	}
}

// Every theme takes the attributes.
func TestFormFieldAttributesEveryTheme(t *testing.T) {
	if err := ensureThemesLoaded(); err != nil {
		t.Fatal(err)
	}

	f := NewForm()

	for _, theme := range []string{"bootstrap", "tailwind", "tailwindv4", "plain"} {
		f.SetTheme(theme)

		got, err := f.formField(fieldAttributesInput{}, "amount", nil, "inputmode", "decimal")
		if err != nil || strings.Count(string(got), ` inputmode="decimal"`) != 1 {
			t.Errorf("%s: %v\n%s", theme, err, got)
		}
	}
}
