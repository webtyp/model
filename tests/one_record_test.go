package model_test

import (
	"testing"

	"webtyp.com/model"
)

type settingsRecord struct{}

func (settingsRecord) OneRecordPerTenant() bool { return true }

type plainRecord struct{}

// A table declared OneRecordPerTenant says so through its generated method; any other record does not.
func TestHasOneRecordPerTenant_OnlyForATableThatDeclaresIt(t *testing.T) {
	if !model.HasOneRecordPerTenant(settingsRecord{}) {
		t.Fatal("a record whose table declares OneRecordPerTenant must report it")
	}
	if model.HasOneRecordPerTenant(plainRecord{}) || model.HasOneRecordPerTenant(nil) {
		t.Fatal("a record without the declaration must not report it")
	}
}
