package model_test

import (
	"testing"

	"webtyp.com/model"
)

// Root-level test (justified): tests for basic Resource construction functions.

func TestResourceOf_Table(t *testing.T) {
	def := &model.Definition{
		Name: "service",
		Fields: model.Fields{
			{Name: "id", DB: &model.FieldDB{PK: true}},
			{Name: "name"},
		},
	}
	got := model.ResourceOf(def)
	if got != "service" {
		t.Errorf("ResourceOf() = %q; want %q", got, "service")
	}
}

// A read model has no key but crud mounts it and requires its name to read it: the screen that lists it needs that name.
func TestResourceOf_ReadModel(t *testing.T) {
	def := &model.Definition{
		Name:   "work_schedule",
		Allow:  model.Read,
		Fields: model.Fields{{Name: "staff_name"}},
	}
	if got := model.ResourceOf(def); got != "work_schedule" {
		t.Errorf("ResourceOf() = %q; want %q", got, "work_schedule")
	}
}

func TestResourceOf_NotATable(t *testing.T) {
	// A Definition with no PK field (an args DTO)
	def := &model.Definition{
		Name: "service_args",
		Fields: model.Fields{
			{Name: "name"},
		},
	}
	got := model.ResourceOf(def)
	if got != "" {
		t.Errorf("ResourceOf() = %q; want %q", got, "")
	}
}

func TestResourceOf_Nil(t *testing.T) {
	got := model.ResourceOf(nil)
	if got != "" {
		t.Errorf("ResourceOf(nil) = %q; want %q", got, "")
	}
}

func TestFeatureResource(t *testing.T) {
	got := model.FeatureResource("api_explorer")
	if got != "api_explorer" {
		t.Errorf("FeatureResource() = %q; want %q", got, "api_explorer")
	}
}
