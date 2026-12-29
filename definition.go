package model

import "webtyp.com/fmt"

// Fields is the ordered list of field definitions of a model.
// Alias (not a named type) so a []Field literal is assignable without conversion.
type Fields = []Field

// Definition is the hand-written, fully-typed source of truth for a model.
// From a Definition, the ormc generator produces the concrete Go struct and its
// zero-reflection plumbing (Schema/Pointers/EncodeFields/DecodeFields/List).
//
// This inverts the previous flow (struct + string tags → generated schema):
// the schema literal is now authored by hand and everything else is derived.
type Definition struct {
	Name   string // model identity: table name, ModelName(), route key
	Fields Fields // ordered schema; Kinds come from model (e.g. model.Text())
	// Wire marks a transport format (a JSON-RPC message, a webhook payload):
	// its field names are protocol, never screen text — langc does not
	// extract them and no form is built from it.
	Wire bool
	// Allow is what the table offers through the API (model.Create | model.Read | …). Zero = nothing: the table is
	// internal to its module. Read is not implied: a table only the module reads leaves it out.
	//
	//	var PostModel = model.Definition{Name: "post", Allow: model.Create | model.Read | model.Update, Fields: …}
	Allow Action
	// Rules says, for each action in Allow, whether the entity has a business rule of its own (AddMyBusinessRule) or crud's
	// checks are enough (HaveNoBusinessRule). An allowed action left undeclared is an error (definitioncheck), never a default.
	//
	//	Rules: model.Rules{Create: model.AddMyBusinessRule, Read: model.HaveNoBusinessRule, Update: model.AddMyBusinessRule}
	Rules Rules
	// MFA is the set of allowed actions that also require a second factor. It must be a subset of Allow (definitioncheck).
	//
	//	MFA: model.Update | model.Delete
	MFA Action
	// OfferedToAgents is the set of allowed actions this module judges worth offering to an AI agent (an MCP client,
	// a WebMCP page assistant). Zero = nothing: an agent never reaches the entity unless the module says so, and the
	// app still chooses which offered entities it opens (appkit). It must be a subset of Allow and share nothing with
	// MFA; offering Delete requires Delete in AgentAsksFirst (definitioncheck).
	//
	//	OfferedToAgents: model.Create | model.Read | model.Update | model.Delete
	OfferedToAgents Action
	// AgentAsksFirst is the set of offered actions an agent must confirm with the person before running: the tool
	// is marked consequential (WebMCP) or destructive (MCP). It must be a subset of OfferedToAgents (definitioncheck).
	//
	//	AgentAsksFirst: model.Delete
	AgentAsksFirst Action
	// ExternalCalls are the calls to other systems that a rule of this entity may ask for, each with its mode and limits written out.
	// Names are unique within the entity; ValidateExternalCalls checks them.
	//
	//	ExternalCalls: []model.ExternalCallDefinition{{Name: "charge", Mode: model.WaitForReply, MaxWaitSeconds: 10}}
	ExternalCalls []ExternalCallDefinition
	// ListsOnlyAfterSearch keeps the entity's list empty until the person types: a read without text returns no rows
	// (crud) and the screen says «Type to search» (crudview). For tables too large to show whole (a patient registry).
	// At least one field must enter text_search (crud refuses the mount otherwise).
	//
	//	var PatientModel = model.Definition{Name: "patient", ListsOnlyAfterSearch: true, …}
	ListsOnlyAfterSearch bool
	// OneRecordPerTenant says the table holds one record per organization, edited in place: its settings, its
	// profile. crud refuses a second create of the same tenant and the screen (crudview) draws that one record's form,
	// already open, with no list and no «+». Needs Create, Read and Update in Allow (definitioncheck).
	//
	//	var SettingsModel = model.Definition{Name: "public_site_settings", OneRecordPerTenant: true, …}
	OneRecordPerTenant bool
	// KeepVersions turns on the table's history (D23): every accepted create, update or delete adds an immutable
	// version (who, on which device, when it was written, the fields and their values), the later written change wins
	// per field and nothing is refused for a clash. The versions older than KeepVersions are purged; the current row
	// never is. Zero = no history. A table that keeps versions has no Revision field (crud refuses the pair).
	//
	//	KeepVersions: model.Years(15)
	KeepVersions Days
	// StaffAlsoDeletes lets the roles that work with the module's records (WorksWithAllRecords, SeesOwnRecords) delete
	// rows of this entity too; without it only a role that manages everything deletes. The entity's own Delete rule
	// says when (definitioncheck requires Delete in Allow with AddMyBusinessRule): an attachment its doctor removes
	// while the visit is open.
	//
	//	var AttachmentModel = model.Definition{Name: "attachment", Allow: model.Create | model.Read | model.Delete, StaffAlsoDeletes: true, …}
	StaffAlsoDeletes bool
	// PublicKind marks which public-site / schema.org concept this table feeds (PublicService, PublicPerson, ...).
	// The zero value (PublicNone) keeps the entire table private; only fields marked with PublicRole are exposed.
	PublicKind PublicKind
	// PublicTiming says when a saved change of this table reaches the public website: with the next Publish (zero
	// value), or by itself (PublishedOnSave) for facts a visitor acts on.
	//
	//	var ClosureModel = model.Definition{Name: "closure", PublicKind: model.PublicHoliday, PublicTiming: model.PublishedOnSave, …}
	PublicTiming PublicTiming
	// Indexes are the indexes this table declares so the database finds rows by those columns without reading the whole table.
	// SQL databases create them (ddl.Sync); indexdb ignores them.
	//
	//	Indexes: []model.Index{{Fields: []string{"tenant_id", "document_type", "rut"}}}
	Indexes []Index
}

// Allower is implemented by the struct ormc generates from a Definition: what the table offers through the API.
// crud mounts only these actions and a screen shows only their buttons.
type Allower interface {
	Allow() Action
}

// TableSlice is a list of a table's rows that also tells what the table allows. ormc implements it on <Entity>List,
// so a screen asking for it does not compile with a list generated before Allow existed.
//
//	view.NewCallerLister(caller, ops, func() model.TableSlice { return &PatientList{} })
type TableSlice interface {
	ModelSlice
	Allower
}

// Field returns the field with the given name and true, or a zero Field and false.
func (d Definition) Field(name string) (Field, bool) {
	for _, f := range d.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// Wirer is implemented by the struct ormc generates from a Definition with
// Wire: true. form.New refuses it: a transport format is never a form.
type Wirer interface {
	Wire() bool
}

// KeySeparator joins the values of a composite primary key into the one id a record has on the wire, in schema order.
// A key value never contains it (crud rejects it on create).
const KeySeparator = "/"

// JoinKey is the wire id of a composite key: JoinKey("r1", "e7") == "r1/e7".
func JoinKey(parts ...string) string {
	return fmt.JoinSlice(parts, KeySeparator)
}

// SplitKey is the inverse of JoinKey; ok is false when id does not have exactly n parts or a part is empty.
//
//	room, equipment, ok := …  // parts, ok := model.SplitKey("r1/e7", 2) → ["r1","e7"], true
func SplitKey(id string, n int) (parts []string, ok bool) {
	if n <= 0 || id == "" {
		return nil, false
	}
	parts = make([]string, 0, n)
	start := 0
	for i := 0; i < len(id); i++ {
		if id[i] == KeySeparator[0] {
			part := id[start:i]
			if part == "" {
				return nil, false
			}
			parts = append(parts, part)
			start = i + 1
		}
	}
	last := id[start:]
	if last == "" {
		return nil, false
	}
	parts = append(parts, last)
	if len(parts) != n {
		return nil, false
	}
	return parts, true
}

// Child is a table whose rows a parent's form shows (Field.ShownInParentForm on the child's foreign key).
// definitionc fills it; nobody writes one by hand.
type Child struct {
	Definition  *Definition       // the child table
	ParentField string            // the child's foreign key: the parent record's id goes here
	NewList     func() TableSlice // an empty list of the child's rows, for reading them
}

// Parent is implemented by the struct definitionc generates for a table that other tables show in its form.
//
//	if p, ok := rec.(model.Parent); ok { for _, c := range p.Children() { … } }
type Parent interface {
	Children() []Child
}

// OneRow says whether the parent has at most one row of this child, shown in place of the parent's own fields
// (Field.OneRowPerParent on the child's foreign key).
//
//	if c.OneRow() { /* draw the row's fields, not a list */ }
func (c Child) OneRow() bool {
	if c.Definition == nil {
		return false
	}
	for _, f := range c.Definition.Fields {
		if f.Name == c.ParentField {
			return f.OneRowPerParent
		}
	}
	return false
}

// ChildChooser is written by hand on a parent record whose children depend on the record itself: a visit booked
// for a procedure shows the procedure's report, a consultation does not. A parent without it shows every child.
//
//	func (h *MedicalHistory) ShowsChild(c model.Child) bool {
//		return c.Definition != &EndoscopyReportModel || h.FormKind == FormPanendoscopy
//	}
type ChildChooser interface {
	ShowsChild(c Child) bool
}

// StartsFromParent is written by hand on a child record whose new row starts with what its parent already says, so
// nobody types it twice: a procedure report starts with the visit's reason as its indication and the normal exam. The
// screen shows the row started this way before anything is saved, and the module's Create rule calls the same method,
// so both start it alike. It fills only what is empty.
//
//	func (r *EndoscopyReport) StartFrom(parent model.Model) {
//		if v, ok := parent.(*MedicalHistory); ok && r.Indication == "" {
//			r.Indication = v.Reason
//		}
//	}
type StartsFromParent interface {
	StartFrom(parent Model)
}
