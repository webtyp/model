package model_test

import (
	"testing"

	"webtyp.com/model"
)

func TestValidatePublic(t *testing.T) {
	t.Run("private by default", func(t *testing.T) {
		def := model.Definition{
			Name:   "internal",
			Fields: model.Fields{{Name: "secret", Type: model.Text()}},
		}
		if err := model.ValidatePublic(def); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("valid public entity with explicit fields", func(t *testing.T) {
		def := model.Definition{
			Name:       "service",
			PublicKind: model.PublicService,
			Fields: model.Fields{
				{Name: "name", Type: model.Text(), PublicRole: model.PublicTitle},
				{Name: "tax_treatment", Type: model.Text()}, // private
			},
		}
		if err := model.ValidatePublic(def); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("PublicKind without public fields fails", func(t *testing.T) {
		def := model.Definition{
			Name:       "service",
			PublicKind: model.PublicService,
			Fields:     model.Fields{{Name: "name", Type: model.Text()}},
		}
		if err := model.ValidatePublic(def); err == nil {
			t.Fatal("expected error when PublicKind has no PublicRole fields")
		}
	})

	t.Run("PublicRole without PublicKind fails", func(t *testing.T) {
		def := model.Definition{
			Name:   "service",
			Fields: model.Fields{{Name: "name", Type: model.Text(), PublicRole: model.PublicTitle}},
		}
		if err := model.ValidatePublic(def); err == nil {
			t.Fatal("expected error when PublicRole is set without PublicKind")
		}
	})

	t.Run("PublicShownWhenTrue requires bool and at least one display field", func(t *testing.T) {
		valid := model.Definition{
			Name:       "staff_member",
			PublicKind: model.PublicPerson,
			Fields: model.Fields{
				{Name: "name", Type: model.Text(), PublicRole: model.PublicTitle},
				{Name: "is_active", Type: model.Bool(), PublicRole: model.PublicShownWhenTrue},
			},
		}
		if err := model.ValidatePublic(valid); err != nil {
			t.Fatalf("valid PublicShownWhenTrue rejected: %v", err)
		}

		nonBool := model.Definition{
			Name:       "staff_member",
			PublicKind: model.PublicPerson,
			Fields: model.Fields{
				{Name: "name", Type: model.Text(), PublicRole: model.PublicTitle},
				{Name: "status", Type: model.Text(), PublicRole: model.PublicShownWhenTrue},
			},
		}
		if err := model.ValidatePublic(nonBool); err == nil {
			t.Fatal("expected error when PublicShownWhenTrue is on non-bool field")
		}

		gateOnly := model.Definition{
			Name:       "staff_member",
			PublicKind: model.PublicPerson,
			Fields: model.Fields{
				{Name: "is_active", Type: model.Bool(), PublicRole: model.PublicShownWhenTrue},
			},
		}
		if err := model.ValidatePublic(gateOnly); err == nil {
			t.Fatal("expected error when PublicShownWhenTrue is the only public field")
		}
	})
}
