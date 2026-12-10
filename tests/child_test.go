package model_test

import (
	"testing"

	"webtyp.com/model"
)

var visitDef = model.Definition{Name: "visit", Fields: model.Fields{{Name: "id", Type: model.Text()}}}

// A report the visit holds once is shown in place of the visit's fields; a list of attachments is not.
func TestChild_OneRowComesFromTheForeignKey(t *testing.T) {
	report := model.Definition{Name: "report", Fields: model.Fields{
		{Name: "id", Type: model.Text()},
		{Name: "visit_id", Type: model.Text(), Ref: &visitDef, ShownInParentForm: true, OneRowPerParent: true},
	}}
	files := model.Definition{Name: "file", Fields: model.Fields{
		{Name: "id", Type: model.Text()},
		{Name: "visit_id", Type: model.Text(), Ref: &visitDef, ShownInParentForm: true},
	}}
	if !(model.Child{Definition: &report, ParentField: "visit_id"}).OneRow() {
		t.Fatal("the report is one row per visit")
	}
	if (model.Child{Definition: &files, ParentField: "visit_id"}).OneRow() {
		t.Fatal("attachments are many rows per visit")
	}
	if (model.Child{}).OneRow() {
		t.Fatal("a child without definition is not one row")
	}
}
