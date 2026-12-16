package model

import "webtyp.com/fmt"

// FieldType represents the abstract storage type of a struct field.
type FieldType int

const (
	FieldText        FieldType = iota // Any string
	FieldInt                          // Any integer
	FieldFloat                        // Any float
	FieldBool                         // Boolean
	FieldBlob                         // Binary data ([]byte)
	FieldStruct                       // Nested struct (implements Fielder)
	FieldIntSlice                     // []int
	FieldStructSlice                  // []Fielder
	FieldRaw                          // Pre-serialized JSON — emitted inline, no quoting
)

var fieldTypeNames = []string{"text", "int", "float", "bool", "blob", "struct", "intslice", "structslice", "raw"}

// RawJSON is a type alias for string that signals pre-serialized JSON content.
// Like encoding/json.RawMessage, it tells the encoder to emit the value inline
// without quoting or re-serializing, avoiding linter warnings about the `json:",raw"` tag.
//
// Usage:
//
//	type Result struct {
//	    Content RawJSON            // no tag needed; type itself conveys intent
//	    Error   RawJSON `json:",omitempty"`
//	}
//
// The encoder detects RawJSON at code-generation time (ormc), marking the field
// as FieldRaw in the Schema(), and webtyp/json handles it without re-serializing.
type RawJSON = string

func (ft FieldType) String() string {
	if int(ft) >= 0 && int(ft) < len(fieldTypeNames) {
		return fieldTypeNames[ft]
	}
	return "unknown"
}

// FieldDB contains database-specific metadata.
// Extracted from Field to keep transport/UI structs lean.
type FieldDB struct {
	PK      bool
	Unique  bool
	AutoInc bool

	// Revision marks the integer column that counts the row's updates. crud writes 1 when the row is created, rejects an update that carries an
	// older value (409) and writes value+1 on each update; a client never writes it directly. At most one per entity, on an Int field (definitioncheck).
	//
	//	{Name: "revision", Type: model.Int(), DB: &model.FieldDB{Revision: true}}
	Revision bool

	// EncryptedOnDevice seals the field's value in a device's database (columncipher, with the person's key): the
	// server keeps it readable, a stolen device does not. Only text or blob fields that no query filters or sorts by;
	// never the key, a unique column or a foreign key (definitioncheck). Kept out of text_search.
	//
	//	{Name: "reason", Type: input.Textarea(), DB: &model.FieldDB{EncryptedOnDevice: true}}
	EncryptedOnDevice bool

	// RefColumn/OnDelete apply only when the owning Field is a scalar foreign key
	// (Field.Ref set — composition kinds carry their ref in the constructor and
	// never set Field.Ref; see Field.Ref doc).
	// Both are optional: RefColumn empty = auto-detect the PK of Ref's table;
	// OnDelete empty = generator default (e.g. CASCADE).
	RefColumn string
	OnDelete  string
}

// Field describes a single field in a struct's schema.
// It provides type metadata, constraint flags, and validation rules
// used by database (orm), transport (json), UI (form), and validation layers.
//
// Validation rules are provided by its Type (Kind) and embedded via Permitted.
// Field.Validate(value) checks both. A nil Type (Kind) is an error — the
// ecosystem is fail-closed by design.
//
// Deterministic Field.Type.Storage() → Go type mapping:
//
// | Storage | Go Type |
// |---|---|
// | FieldText, FieldRaw | string |
// | FieldInt | int64 |
// | FieldFloat | float64 |
// | FieldBool | bool |
// | FieldBlob | []byte |
// | FieldBlob (kind "vector") | []byte — dim*4 little-endian float32 |
// | FieldIntSlice | []int |
// | FieldStruct | type of the kind's ref — Struct(ref) |
// | FieldStructSlice | [] of the kind's ref — StructSlice(ref) |
type Field struct {
	Name string
	// Label is the text a person sees for this field, in ENGLISH
	// ("IP address", "Active"). It is a translation key for webtyp.com/lang:
	// UIs show it through lang.Translate, and the langc generator collects it.
	// Empty → UIs derive it from Name ("is_active" → "is active").
	Label string
	// Help is a persistent instruction shown under the field, in ENGLISH
	// ("Format: 12.345.678-9"). It is a translation key, like Label. Put
	// instructions here, never in a placeholder (which only shows an example
	// and disappears while typing). Empty → no help is shown.
	Help      string
	Type      Kind
	NotNull   bool     // false is a value: NotNull on a bool only means the column is NOT NULL
	OmitEmpty bool     // omit from JSON when zero value
	DB        *FieldDB // nil for formonly/transport structs
	// Ref is the Definition of the table this column references (scalar foreign key).
	// e.g. a "staff_id int64" field pointing to StaffModel. It drives DDL FK constraint
	// generation (FieldExt/SchemaExt) — see FieldDB.RefColumn/OnDelete.
	// It does NOT change the field's Go type, which stays the plain scalar mapping from Type.
	//
	// Composition (FieldStruct/FieldStructSlice) no longer uses this slot; the nested
	// Definition is now a mandatory parameter of the Kind constructor (model.Struct(ref)).
	// Setting Field.Ref on a composition field is a contradiction and results in a
	// generation error in ormc.
	//
	// A *Definition with a bidirectional Ref to another package-level Definition in the same
	// package cannot be expressed as a single literal (Go rejects it: "initialization cycle") —
	// this is a Go language limitation, not a model design gap. Two-phase assignment via init()
	// is a workaround but is out of scope for ormc to auto-detect; report it if ever needed.
	Ref *Definition
	// Item says which field of model.Item this field fills when the record is shown
	// in a list: ItemLabel, ItemDescription (several are joined in field order) or
	// ItemBadge. The zero value keeps it out. ormc generates Item() from these marks.
	Item ItemSlot
	// Options is the Definition whose records fill this field's choices (a select)
	// when the field is NOT a foreign key; a foreign key says it with Ref, which
	// fills the choices too. Setting both is an error (ValidateItem).
	Options *Definition
	// AlsoSetsField is the name of ANOTHER field of this definition that this
	// field's input also sets when the person commits it: an age typed in a
	// birthdate also sets "estimated". The input decides the value (it must
	// implement input.AlsoSetter); form fails at New if it does not, or if the
	// named field does not exist. Empty → the field sets nothing else.
	//
	// Example: {Name: "birthdate", Type: agedate.New(), AlsoSetsField: "birthdate_estimated"}
	AlsoSetsField string
	// ShownWhen shows this field only while another field holds one of the
	// listed values (see When). The zero value always shows it.
	ShownWhen When
	// ShownInParentForm, on a foreign key (Ref set), shows this table's rows inside the form of the record the key
	// points at: a medical history lists its attachments, and a file dropped there becomes a new row with this field
	// set to that record's id. The parent never names its children (Go refuses two Definitions that point at each
	// other: "initialization cycle"); definitionc writes the parent's Children() from this mark.
	//
	// Example: {Name: "medical_history_id", Type: model.Text(), Ref: &MedicalHistoryModel, ShownInParentForm: true}
	ShownInParentForm bool
	// KeptBesideChild keeps this field of a parent in its form while a OneRowPerParent child's fields replace the
	// others: the visit's prescription stays beside the procedure report, so every visit writes it in one place. The
	// fields not kept are only out of sight: their values stay and are saved as they are.
	//
	// Example: {Name: "prescription", Type: input.TextArea(), KeptBesideChild: true}
	KeptBesideChild bool
	// OneRowPerParent, beside ShownInParentForm, says the parent has at most one row of this table, written in place:
	// the parent's form shows this row's fields INSTEAD of its own (a procedure report replaces the visit's free
	// text), except those marked KeptBesideChild. A new parent that shows it is a draft: the row is shown started from
	// it (model.StartsFromParent) and the first change saves the parent, then creates the row; an existing parent
	// without a row gets it on the first change; then it is updated field by field. Which records show it:
	// model.ChildChooser.
	//
	// Example: {Name: "medical_history_id", Type: model.Text(), Ref: &MedicalHistoryModel, ShownInParentForm: true, OneRowPerParent: true}
	OneRowPerParent bool
	Exclude         bool // field exists on the generated struct but is NOT part of
	// Pointers()/EncodeFields()/DecodeFields() — no persistence, no wire codec.
	// Use for hand-managed data the struct must carry but ormc must not touch
	// (e.g. a password hash set via a side channel, never scanned/serialized).
	// ServerOnly marks a field only the server writes: a computed balance, the
	// author (created_by), a timestamp (updated_at), the tenant. It stays on the
	// wire for reading, but a create or update request that carries it is
	// rejected by webtyp.com/crud before the module runs, and forms do not show
	// it as an input. The zero value (false) lets the client write the field.
	//
	// Example: {Name: "balance", Type: model.Int(), ServerOnly: true}
	ServerOnly bool
	// HiddenFromRecordOwner hides internal fields (notes, active flags) when the caller uses the module in SeesOwnRecords.
	HiddenFromRecordOwner bool
	Permitted             // embedded: validation rules (characters, min/max)
}

// IsPK returns true if the field is a Primary Key.
func (f Field) IsPK() bool { return f.DB != nil && f.DB.PK }

// IsUnique returns true if the field has a Unique constraint.
func (f Field) IsUnique() bool { return f.DB != nil && f.DB.Unique }

// IsRevision returns true if the field is the row's revision counter.
func (f Field) IsRevision() bool { return f.DB != nil && f.DB.Revision }

// IsEncryptedOnDevice returns true if the field is sealed in a device's database (FieldDB.EncryptedOnDevice).
func (f Field) IsEncryptedOnDevice() bool { return f.DB != nil && f.DB.EncryptedOnDevice }

// IsAutoInc returns true if the field is Auto-Increment.
func (f Field) IsAutoInc() bool { return f.DB != nil && f.DB.AutoInc }

// Validate checks a string value against this field's constraints.
// Checks NotNull first, then Kind, then Permitted (length and chars).
//
// Security note: standard Kinds (Text, Int, Float, Bool) provide an input-boundary
// floor (A03 Injection/XSS) by using whitelists that exclude HTML-dangerous
// characters. ValidateFields provides implicit fail-closed protection for
// form-submitted data. Data from external sources (DB reads, API responses)
// bypasses this check and must be encoded at the output layer.
//
// The base Text kind's charset is a DEFAULT floor, not a mandate: a field
// that declares its own positive whitelist (Letters/Numbers/Extra/...)
// REPLACES it — the author's explicit charset governs (e.g. a CSS-selector
// field permitting '#'). The author then owns the XSS exposure of any
// dangerous character it whitelists (encode at the output layer). Semantic
// kinds (email, ...) and non-text kinds (Int, Float, Bool) always validate.
func (f Field) Validate(value string) error {
	err := f.validate(value)
	if err == nil {
		return nil
	}
	if _, ok := err.(*FieldError); ok {
		return err
	}
	return &FieldError{Field: f.Name, Err: err}
}

func (f Field) validate(value string) error {
	if f.NotNull && value == "" {
		return fmt.Err(f.Name, "required")
	}
	if value == "" {
		return nil // empty + not required = ok
	}

	if f.Type == nil {
		return fmt.Err(f.Name, "kind required")
	}

	// Baseline kind validation — skipped only when the field declares its
	// own positive whitelist AND the kind is the base Text kind (its floor
	// is a default; an explicit field charset replaces it).
	skipKindFloor := f.hasPositiveCharRules() && f.Type.Name() == fieldTypeNames[FieldText]
	if !skipKindFloor {
		if err := f.Type.Validate(value); err != nil {
			return fmt.Err(f.Name, err)
		}
	}

	// Always check length if configured, regardless of character rules
	if f.Minimum > 0 || f.Maximum > 0 {
		if err := f.validateLength(f.Name, value); err != nil {
			return err
		}
	}

	// Only run character/substring validation if any char-rule is configured
	if f.hasPermittedRules() {
		return f.validateChars(f.Name, value)
	}
	return nil
}

// hasPermittedRules returns true if any character-based Permitted field is non-zero.
func (f Field) hasPermittedRules() bool {
	return f.hasPositiveCharRules() ||
		len(f.NotAllowed) > 0 || f.StartWith != nil
}

// hasPositiveCharRules returns true if the field declares an explicit
// character whitelist. NotAllowed/StartWith alone don't count: they
// restrict, they don't define a charset — so they never lift the kind floor.
func (f Field) hasPositiveCharRules() bool {
	return f.Letters || f.Tilde || f.Numbers || f.Spaces ||
		f.BreakLine || f.Tab || len(f.Extra) > 0
}

// PermittedOver is the rules a control built for f enforces: base (the
// control's own defaults) with what f declares laid on top, exactly as
// Field.Validate applies them on the server. A declared charset REPLACES the
// control's (the author's explicit whitelist governs); a declared Minimum,
// Maximum, NotAllowed or StartWith replaces only itself.
//
//	rules := field.PermittedOver(input.Permitted)
func (f Field) PermittedOver(base Permitted) Permitted {
	p := base
	if f.hasPositiveCharRules() {
		p.Letters, p.Tilde, p.Numbers = f.Letters, f.Tilde, f.Numbers
		p.Spaces, p.BreakLine, p.Tab, p.Extra = f.Spaces, f.BreakLine, f.Tab, f.Extra
	}
	if f.Minimum > 0 {
		p.Minimum = f.Minimum
	}
	if f.Maximum > 0 {
		p.Maximum = f.Maximum
	}
	if len(f.NotAllowed) > 0 {
		p.NotAllowed = f.NotAllowed
	}
	if f.StartWith != nil {
		p.StartWith = f.StartWith
	}
	return p
}

// ValidateVector checks the SHAPE of b for field f: a multiple of four bytes,
// and exactly f.Type.Dim()*4 bytes when the kind declares a dimension. A nil or
// empty b is accepted for a nullable field and rejected when f.NotNull.
//
// It cannot check more than that. A column holding a whole shard of vectors is
// a Blob() — count*dim floats, no fixed dimension — so for those this verifies
// the multiple-of-four invariant only, and the real dimension agreement is the
// caller's (vectordb compares vec_index.dim against len(data)/4/count).
func ValidateVector(f Field, b []byte) error {
	if len(b) == 0 {
		if f.NotNull {
			return &FieldError{Field: f.Name, Err: fmt.Err("field", f.Name, "is required")}
		}
		return nil
	}
	if len(b)%4 != 0 {
		return &FieldError{Field: f.Name, Err: fmt.Err("field", f.Name, "vector length", len(b), "is not a multiple of 4")}
	}
	if d, ok := f.Type.(Dimensional); ok && len(b)/4 != d.Dim() {
		return &FieldError{Field: f.Name, Err: fmt.Err("field", f.Name, "expects", d.Dim(), "dimensions, got", len(b)/4)}
	}
	return nil
}

// CRUD action bytes — the single source of truth for the ecosystem-wide
// action convention used by Validator, ValidateFields, and downstream
// libraries (crudp HTTP mapping, mcp Tool.Action / RBAC, form).
//
// Deliberately plain byte constants (not a named type) so every existing
// `action byte` signature accepts them unchanged.
//
// Not to be confused with orm.Action (an int enum describing query
// execution plans) — that is a different, orm-internal concept.
const (
	ActionCreate byte = 'c'
	ActionRead   byte = 'r'
	ActionUpdate byte = 'u'
	ActionDelete byte = 'd'
)

// ValidateFields validates all fields of a Fielder based on the action.
// For each FieldText field, reads the string value and calls Field.Validate.
// For non-text fields with NotNull, checks against zero value.
//
// Common actions are ActionCreate, ActionUpdate, and ActionDelete.
//
// This is the single validation entry point — ormc-generated Validate()
// methods call this function first.
func ValidateFields(action byte, f Fielder) error {
	return validateFields(action, f, false)
}

// ValidateInput validates what a client sent: the same rules as ValidateFields,
// except that ServerOnly fields are skipped, because the server fills them after
// this check (a NotNull tenant_id arrives empty and is valid input). The transport
// rejects a ServerOnly field that carries a value separately (webtyp.com/crud).
//
//	if err := model.ValidateInput(model.ActionCreate, rec); err != nil { return err }
func ValidateInput(action byte, f Fielder) error {
	return validateFields(action, f, true)
}

func validateFields(action byte, f Fielder, skipServerOnly bool) error {
	schema := f.Schema()
	ptrs := f.Pointers()
	for i, field := range schema {
		if skipServerOnly && field.ServerOnly {
			continue
		}
		if field.Type == nil {
			return &FieldError{Field: field.Name, Err: fmt.Err(field.Name, "kind required")}
		}
		ft := field.Type.Storage()

		// ActionDelete: only PK required, skip everything else
		if action == ActionDelete {
			if field.IsPK() {
				switch ft {
				case FieldText, FieldRaw:
					val, _ := ReadStringPtr(ptrs[i])
					if val == "" {
						return &FieldError{Field: field.Name, Err: fmt.Err(field.Name, "required")}
					}
				default:
					if IsZeroPtr(ptrs[i], ft) {
						return &FieldError{Field: field.Name, Err: fmt.Err(field.Name, "required")}
					}
				}
			}
			continue
		}

		// ActionCreate: skip PK+AutoInc (DB assigns it)
		if action == ActionCreate && field.IsPK() && field.IsAutoInc() {
			continue
		}

		switch ft {
		case FieldText, FieldRaw:
			val, _ := ReadStringPtr(ptrs[i])

			// PK always required (in ActionCreate without AutoInc, in ActionUpdate, and any other)
			if field.IsPK() && val == "" {
				return &FieldError{Field: field.Name, Err: fmt.Err(field.Name, "required")}
			}

			if err := field.Validate(val); err != nil {
				return err
			}

		case FieldStruct:
			// Recursive validation for nested structs
			if validator, ok := ptrs[i].(Validator); ok {
				if err := validator.Validate(action); err != nil {
					return err
				}
			} else if fielder, ok := ptrs[i].(Fielder); ok {
				if err := ValidateFields(action, fielder); err != nil {
					return err
				}
			}

		default:
			// PK always required
			if field.IsPK() && IsZeroPtr(ptrs[i], ft) {
				return &FieldError{Field: field.Name, Err: fmt.Err(field.Name, "required")}
			}
			// Non-text fields: only check NotNull (zero value check)
			if field.NotNull && ft != FieldBool && IsZeroPtr(ptrs[i], ft) { // false is a value: NotNull on a bool only means the column is NOT NULL
				return &FieldError{Field: field.Name, Err: fmt.Err(field.Name, "required")}
			}
		}
	}
	return nil
}

// IsZeroPtr checks if a pointer points to a zero value.
func IsZeroPtr(ptr any, ft FieldType) bool {
	switch ft {
	case FieldText, FieldRaw:
		if p, ok := ptr.(*string); ok && p != nil {
			return *p == ""
		}
	case FieldInt:
		switch p := ptr.(type) {
		case *int64:
			return *p == 0
		case *int:
			return *p == 0
		case *int32:
			return *p == 0
		case *uint:
			return *p == 0
		case *uint32:
			return *p == 0
		case *uint64:
			return *p == 0
		}
	case FieldFloat:
		switch p := ptr.(type) {
		case *float64:
			return *p == 0
		case *float32:
			return *p == 0
		}
	case FieldBool:
		if p, ok := ptr.(*bool); ok {
			return !*p
		}
	case FieldBlob:
		if p, ok := ptr.(*[]byte); ok {
			return len(*p) == 0
		}
	case FieldIntSlice:
		if p, ok := ptr.(*[]int); ok {
			return len(*p) == 0
		}
	case FieldStructSlice:
		// Since we handle various slice types and webtyp avoids reflection,
		// we check for nil pointer or rely on the specific implementation to provide length.
		// For zero-check purposes, if it's a pointer to a slice, we check if it's nil.
		return ptr == nil
	}
	return false
}

// ReadValues reads field values through Pointers by dereferencing based on Storage type.
// Used by consumers that need []any (e.g., orm for SQL args).
// Hot-path consumers (json, form) should read through Pointers directly to avoid boxing.
func ReadValues(schema []Field, ptrs []any) []any {
	vals := make([]any, len(schema))
	for i, f := range schema {
		if ptrs[i] == nil || f.Type == nil {
			continue
		}
		switch f.Type.Storage() {
		case FieldText, FieldRaw:
			if p, ok := ptrs[i].(*string); ok && p != nil {
				vals[i] = *p
			}
		case FieldInt:
			switch p := ptrs[i].(type) {
			case *int64:
				if p != nil {
					vals[i] = *p
				}
			case *int:
				if p != nil {
					vals[i] = *p
				}
			case *int32:
				if p != nil {
					vals[i] = *p
				}
			case *uint:
				if p != nil {
					vals[i] = *p
				}
			case *uint32:
				if p != nil {
					vals[i] = *p
				}
			case *uint64:
				if p != nil {
					vals[i] = *p
				}
			}
		case FieldFloat:
			switch p := ptrs[i].(type) {
			case *float64:
				if p != nil {
					vals[i] = *p
				}
			case *float32:
				if p != nil {
					vals[i] = *p
				}
			}
		case FieldBool:
			if p, ok := ptrs[i].(*bool); ok && p != nil {
				vals[i] = *p
			}
		case FieldBlob:
			if p, ok := ptrs[i].(*[]byte); ok && p != nil {
				vals[i] = *p
			}
		case FieldStruct:
			vals[i] = ptrs[i] // pointer to nested struct IS the Fielder
		case FieldIntSlice:
			if p, ok := ptrs[i].(*[]int); ok && p != nil {
				vals[i] = *p
			}
		case FieldStructSlice:
			vals[i] = ptrs[i] // Pass the slice pointer as is
		}
	}
	return vals
}

// WriteValues is the inverse of ReadValues: it writes vals back through ptrs, field by field. A nil entry leaves
// its field as it is, so a caller that clears the entries it does not want writes only some fields:
//
//	vals := model.ReadValues(schema, edited.Pointers())
//	model.WriteValues(schema, cached.Pointers(), vals) // cached now holds edited's values
//
// Nested struct fields are skipped: ReadValues hands their pointer, which belongs to the record it was read from.
func WriteValues(schema []Field, ptrs []any, vals []any) {
	for i := range schema {
		if i >= len(ptrs) || i >= len(vals) || vals[i] == nil || ptrs[i] == nil {
			continue
		}
		switch p := ptrs[i].(type) {
		case *string:
			if v, ok := vals[i].(string); ok {
				*p = v
			}
		case *int64:
			if v, ok := vals[i].(int64); ok {
				*p = v
			}
		case *int:
			if v, ok := vals[i].(int); ok {
				*p = v
			}
		case *int32:
			if v, ok := vals[i].(int32); ok {
				*p = v
			}
		case *uint:
			if v, ok := vals[i].(uint); ok {
				*p = v
			}
		case *uint32:
			if v, ok := vals[i].(uint32); ok {
				*p = v
			}
		case *uint64:
			if v, ok := vals[i].(uint64); ok {
				*p = v
			}
		case *float64:
			if v, ok := vals[i].(float64); ok {
				*p = v
			}
		case *float32:
			if v, ok := vals[i].(float32); ok {
				*p = v
			}
		case *bool:
			if v, ok := vals[i].(bool); ok {
				*p = v
			}
		case *[]byte:
			if v, ok := vals[i].([]byte); ok {
				*p = v
			}
		case *[]int:
			if v, ok := vals[i].([]int); ok {
				*p = v
			}
		}
	}
}

// ZeroValues writes the zero value into the fields of schema that keep says, through the same pointer kinds WriteValues knows.
func ZeroValues(schema []Field, ptrs []any, keep func(Field) bool) {
	for i := range schema {
		if i >= len(ptrs) || ptrs[i] == nil || !keep(schema[i]) {
			continue
		}
		switch p := ptrs[i].(type) {
		case *string:
			*p = ""
		case *int64:
			*p = 0
		case *int:
			*p = 0
		case *int32:
			*p = 0
		case *uint:
			*p = 0
		case *uint32:
			*p = 0
		case *uint64:
			*p = 0
		case *float64:
			*p = 0
		case *float32:
			*p = 0
		case *bool:
			*p = false
		case *[]byte:
			*p = nil
		case *[]int:
			*p = nil
		}
	}
}

// ReadStringPtr reads a string from a typed pointer.
// Returns the string value and true if the pointer is *string, or ("", false) otherwise.
func ReadStringPtr(ptr any) (string, bool) {
	if p, ok := ptr.(*string); ok && p != nil {
		return *p, true
	}
	return "", false
}
