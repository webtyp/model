package model_test

import (
	"testing"

	"webtyp.com/model"
)

func TestField_EncryptedOnDeviceIsReported(t *testing.T) {
	f := model.Field{Name: "reason", Type: model.Text(), DB: &model.FieldDB{EncryptedOnDevice: true}}
	if !f.IsEncryptedOnDevice() || (model.Field{Name: "x", Type: model.Text()}).IsEncryptedOnDevice() {
		t.Fatal("IsEncryptedOnDevice must follow FieldDB.EncryptedOnDevice, and be false without DB")
	}
}

func TestTextSearch_SkipsFieldsEncryptedOnDevice(t *testing.T) {
	schema := []model.Field{
		{Name: "id", Type: searchKind{model.Text()}, DB: &model.FieldDB{PK: true}},
		{Name: "name", Type: searchKind{model.Text()}},
		{Name: "reason", Type: searchKind{model.Text()}, DB: &model.FieldDB{EncryptedOnDevice: true}},
	}
	got := model.TextSearchFields(schema)
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("TextSearchFields = %v, want [1] (name only)", got)
	}
}
