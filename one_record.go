package model

// OneRecordOnly is implemented by the struct definitionc generates from a Definition with OneRecordPerTenant: the
// table holds one record per organization, edited in place (webtyp.com/crud refuses a second create; the screen of
// webtyp.com/layout/crudview shows only that record's form).
type OneRecordOnly interface {
	OneRecordPerTenant() bool
}

// HasOneRecordPerTenant reports whether rec belongs to a table that holds one record per organization.
//
//	if model.HasOneRecordPerTenant(rec) { /* open its form, no list */ }
func HasOneRecordPerTenant(rec any) bool {
	o, ok := rec.(OneRecordOnly)
	return ok && o.OneRecordPerTenant()
}
