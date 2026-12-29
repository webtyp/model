package model_test

import (
	"testing"

	. "webtyp.com/model"
)

// Bug proof (2026-07-10, devbrowser TestRobustInteraction/TestBrowserSwipe):
// a Definition author declares Type: Text() and explicitly permits extra
// characters on the Field's embedded Permitted (e.g. '#' for CSS selectors).
// Expected (author intent): the explicit field-level whitelist governs.
// Actual: Field.Validate runs the Kind's charset floor FIRST and
// unconditionally, so Text() rejects "#btn" before the field's Permitted is
// even consulted — field-level rules can only tighten, never extend.
func TestFieldPermitted_ExtendsTextKindCharset(t *testing.T) {
	selector := Field{
		Name:    "selector",
		Type:    Text(),
		NotNull: true,
		Permitted: Permitted{
			Letters: true,
			Numbers: true,
			Spaces:  true,
			Extra:   []rune("#.-_[]='\"()>~+*:,"), // CSS selector charset
		},
	}

	cases := []string{
		"#btn",
		".card > a[href='#top']",
		"div.item:nth-child(2)",
	}
	for _, value := range cases {
		if err := selector.Validate(value); err != nil {
			t.Errorf("author explicitly permitted these chars on the Field, but Validate(%q) = %v", value, err)
		}
	}
}

type fakeTextareaKind struct{ floor Permitted }

func (k fakeTextareaKind) Name() string        { return "textarea" }
func (k fakeTextareaKind) Storage() FieldType  { return FieldText }
func (k fakeTextareaKind) Validate(s string) error { return k.floor.Validate("textarea", s) }

// Regression: textarea is a free-text base kind whose default Permitted is
// replaced on the client by Field.PermittedOver; the server must apply the same
// rule when the field declares an explicit positive whitelist (e.g. Markdown).
func TestFieldPermitted_ExtendsTextareaKindCharset(t *testing.T) {
	body := Field{
		Name: "body",
		Type: fakeTextareaKind{floor: Permitted{Letters: true, Numbers: true, Spaces: true, BreakLine: true, Extra: []rune(".,-")}},
		Permitted: Permitted{
			Letters:   true,
			Numbers:   true,
			Tilde:     true,
			Spaces:    true,
			BreakLine: true,
			Extra:     []rune("**[]()#/¿¡?!.,-"),
		},
	}
	if err := body.Validate("## ¿Quiénes somos?\n**Hola** [link](/about)"); err != nil {
		t.Fatalf("textarea with explicit Permitted failed: %v", err)
	}
	if err := body.Validate("<script>alert(1)</script>"); err == nil {
		t.Fatal("chars outside the explicit textarea whitelist must keep failing")
	}
}

// Control: the same field-level Permitted still rejects what the author did
// NOT include (the whitelist governs in both directions).
func TestFieldPermitted_StillRejectsUnlisted(t *testing.T) {
	selector := Field{
		Name: "selector",
		Type: Text(),
		Permitted: Permitted{
			Letters: true,
			Numbers: true,
			Extra:   []rune("#"),
		},
	}
	if err := selector.Validate("<script>"); err == nil {
		t.Error("chars outside the field whitelist must keep failing")
	}
}
