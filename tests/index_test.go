package model_test

import (
	"testing"

	"webtyp.com/model"
)

func TestIndexName(t *testing.T) {
	got := model.IndexName("client", model.Index{Fields: []string{"tenant_id", "rut"}})
	if got != "idx_client_tenant_id_rut" {
		t.Fatalf("got %q, want %q", got, "idx_client_tenant_id_rut")
	}

	gotUnique := model.IndexName("client", model.Index{Fields: []string{"tenant_id", "rut"}, Unique: true})
	if gotUnique != "ux_client_tenant_id_rut" {
		t.Fatalf("got %q, want %q", gotUnique, "ux_client_tenant_id_rut")
	}
}
