package autotask_test

import (
	"reflect"
	"testing"

	"github.com/tphakala/go-autotask/autotasktest"
	"github.com/tphakala/go-autotask/metadata"
)

func TestMetadataGetEntityInfo(t *testing.T) {
	t.Parallel()
	_, client := autotasktest.NewServer(t,
		autotasktest.WithEntityMetadata("Companies",
			autotasktest.EntityInfoResponse{
				Name:                 "Companies",
				CanCreate:            true,
				CanUpdate:            true,
				CanDelete:            false,
				CanQuery:             true,
				HasUserDefinedFields: true,
			},
			nil,
			nil,
		),
	)

	info, err := metadata.GetEntityInfo(t.Context(), client, "Companies")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Companies" {
		t.Fatalf("Name = %q; want Companies", info.Name)
	}
	if !info.CanCreate {
		t.Fatal("expected CanCreate = true")
	}
	if !info.CanUpdate {
		t.Fatal("expected CanUpdate = true")
	}
	if info.CanDelete {
		t.Fatal("expected CanDelete = false")
	}
	if !info.CanQuery {
		t.Fatal("expected CanQuery = true")
	}
	if !info.HasUserDefinedFields {
		t.Fatal("expected HasUserDefinedFields = true")
	}
}

func TestMetadataGetFields(t *testing.T) {
	t.Parallel()
	_, client := autotasktest.NewServer(t,
		autotasktest.WithEntityMetadata("Companies",
			autotasktest.EntityInfoResponse{Name: "Companies"},
			[]autotasktest.FieldInfoResponse{
				{Name: "id", DataType: "integer", IsRequired: true, IsReadOnly: true},
				{Name: "companyName", DataType: "string", IsRequired: true},
				{Name: "phone", DataType: "string"},
			},
			nil,
		),
	)

	fields, err := metadata.GetFields(t.Context(), client, "Companies")
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 {
		t.Fatalf("got %d fields, want 3", len(fields))
	}
	if fields[0].Name != "id" {
		t.Fatalf("fields[0].Name = %q; want id", fields[0].Name)
	}
	if fields[0].Type != "integer" {
		t.Fatalf("fields[0].Type = %q; want integer", fields[0].Type)
	}
	if !fields[0].IsRequired {
		t.Fatal("id should be required")
	}
	if !fields[0].IsReadOnly {
		t.Fatal("id should be read-only")
	}
	if fields[1].Name != "companyName" { //nolint:goconst // test assertion
		t.Fatalf("fields[1].Name = %q; want companyName", fields[1].Name)
	}
	if !fields[1].IsRequired {
		t.Fatal("companyName should be required")
	}
	if fields[2].Name != "phone" {
		t.Fatalf("fields[2].Name = %q; want phone", fields[2].Name)
	}
	if fields[2].IsRequired {
		t.Fatal("phone should not be required")
	}
}

func TestMetadataGetUDFs(t *testing.T) {
	t.Parallel()
	_, client := autotasktest.NewServer(t,
		autotasktest.WithEntityMetadata("Companies",
			autotasktest.EntityInfoResponse{Name: "Companies"},
			nil,
			[]autotasktest.UDFInfoResponse{
				{Name: "CustomField1", Label: "Custom Field 1", DataType: "string", Length: 50, IsRequired: false},
				{
					Name: "CustomField2", Label: "Custom Field 2", DataType: "integer", IsRequired: true,
					IsPickList: true,
					PickListValues: []autotasktest.PickListValueResponse{
						{Value: "1", Label: "Gold", IsActive: true, SortOrder: 1},
						{Value: "2", Label: "Silver", SortOrder: 2},
					},
				},
			},
		),
	)

	udfs, err := metadata.GetUDFs(t.Context(), client, "Companies")
	if err != nil {
		t.Fatal(err)
	}
	if len(udfs) != 2 {
		t.Fatalf("got %d UDFs, want 2", len(udfs))
	}
	if udfs[0].Name != "CustomField1" {
		t.Fatalf("udfs[0].Name = %q; want CustomField1", udfs[0].Name)
	}
	if udfs[0].Type != "string" {
		t.Fatalf("udfs[0].Type = %q; want string", udfs[0].Type)
	}
	if udfs[0].IsRequired {
		t.Fatal("CustomField1 should not be required")
	}
	if udfs[0].Length != 50 {
		t.Fatalf("udfs[0].Length = %d; want 50", udfs[0].Length)
	}
	if udfs[1].Name != "CustomField2" {
		t.Fatalf("udfs[1].Name = %q; want CustomField2", udfs[1].Name)
	}
	if udfs[1].Type != "integer" {
		t.Fatalf("udfs[1].Type = %q; want integer", udfs[1].Type)
	}
	if !udfs[1].IsRequired {
		t.Fatal("CustomField2 should be required")
	}
	if udfs[0].IsPickList || len(udfs[0].PickListValues) != 0 {
		t.Fatalf("CustomField1 = %+v; want no picklist", udfs[0])
	}
	wantValues := []metadata.PickListValue{
		{Value: "1", Label: "Gold", IsActive: true, SortOrder: 1},
		{Value: "2", Label: "Silver", SortOrder: 2},
	}
	if !udfs[1].IsPickList || !reflect.DeepEqual(udfs[1].PickListValues, wantValues) {
		t.Fatalf("CustomField2 picklist = %v %+v; want true %+v", udfs[1].IsPickList, udfs[1].PickListValues, wantValues)
	}
}

func TestMetadataDefaultResponse(t *testing.T) {
	t.Parallel()
	// With no metadata configured, the mock server answers every metadata call
	// with its result member present.
	_, client := autotasktest.NewServer(t)

	info, err := metadata.GetEntityInfo(t.Context(), client, "Tickets")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Tickets" {
		t.Fatalf("Name = %q; want Tickets", info.Name)
	}
	if !info.CanCreate {
		t.Fatal("expected default CanCreate = true")
	}
	if !info.CanUpdate {
		t.Fatal("expected default CanUpdate = true")
	}
	if !info.CanQuery {
		t.Fatal("expected default CanQuery = true")
	}
	if info.CanDelete {
		t.Fatal("expected default CanDelete = false")
	}
	if info.HasUserDefinedFields {
		t.Fatal("expected default HasUserDefinedFields = false")
	}

	fields, err := metadata.GetFields(t.Context(), client, "Tickets")
	if err != nil {
		t.Fatalf("GetFields: %v", err)
	}
	if len(fields) != 0 {
		t.Fatalf("default fields = %d; want 0", len(fields))
	}
	udfs, err := metadata.GetUDFs(t.Context(), client, "Tickets")
	if err != nil {
		t.Fatalf("GetUDFs: %v", err)
	}
	if len(udfs) != 0 {
		t.Fatalf("default udfs = %d; want 0", len(udfs))
	}
}

func TestMetadataGetFieldsLengthQueryableReference(t *testing.T) {
	t.Parallel()
	_, client := autotasktest.NewServer(t,
		autotasktest.WithEntityMetadata("Tickets",
			autotasktest.EntityInfoResponse{Name: "Tickets"},
			[]autotasktest.FieldInfoResponse{
				{Name: "description", DataType: "string", Length: 8000, IsQueryable: true},
				{Name: "companyID", DataType: "integer", IsReference: true, ReferenceEntityType: "Company"},
				{Name: "secret", DataType: "string"},
			},
			nil,
		),
	)

	fields, err := metadata.GetFields(t.Context(), client, "Tickets")
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 {
		t.Fatalf("got %d fields, want 3", len(fields))
	}
	if fields[0].Length != 8000 || !fields[0].IsQueryable || fields[0].IsReference {
		t.Fatalf("description = %+v; want Length 8000, queryable, not a reference", fields[0])
	}
	if !fields[1].IsReference || fields[1].ReferenceEntityType != "Company" || fields[1].Length != 0 {
		t.Fatalf("companyID = %+v; want a reference to Company with no length", fields[1])
	}
	if fields[2].Length != 0 || fields[2].IsQueryable || fields[2].IsReference || fields[2].ReferenceEntityType != "" {
		t.Fatalf("secret = %+v; want all new fields zero", fields[2])
	}
}
