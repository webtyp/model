package model

import "webtyp.com/fmt"

const (
	indexPrefix       = "idx_"
	uniqueIndexPrefix = "ux_"
	indexFieldSep     = "_"
)

// Index is an index a table declares: the database finds rows by these columns without reading the whole table.
// Fields are column names of the same Definition, in order: a read that filters by the first one (and the next ones)
// uses it. Unique also refuses two rows with the same values in all of them (per tenant: put tenant_id first).
// SQL databases create it (ddl.Sync); the browser's indexdb ignores it, because a device keeps only its own scope.
//
//	Indexes: []model.Index{{Fields: []string{"tenant_id", "document_type", "rut"}}}
type Index struct {
	Fields []string
	Unique bool
}

// Indexed is implemented by generated models whose Definition declares Indexes (definitionc).
type Indexed interface {
	Indexes() []Index
}

// IndexName returns the database index name for table and ix:
// idx_<table>_<field1>_<field2>... (or ux_ when ix.Unique is true).
func IndexName(table string, ix Index) string {
	prefix := indexPrefix
	if ix.Unique {
		prefix = uniqueIndexPrefix
	}
	return prefix + table + indexFieldSep + fmt.JoinSlice(ix.Fields, indexFieldSep)
}
