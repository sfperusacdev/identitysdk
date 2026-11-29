package usecase

import (
	"encoding/json"
	"testing"

	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
)

func TestSyncRequestPreservesIntegerPrecision(t *testing.T) {
	var req TableSyncRequest
	err := json.Unmarshal([]byte(`{"table_name":"items","payload":[{"id":"acme.x","value":9223372036854775807}]}`), &req)
	if err != nil {
		t.Fatal(err)
	}
	value, err := normalizeValue(req.Payload[0]["value"], descriptor.TableColumn{ColumnType: "bigint"})
	if err != nil || value != int64(9223372036854775807) {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestNormalizeIntegerBounds(t *testing.T) {
	for _, tc := range []struct {
		name, kind, number string
		wantError          bool
	}{
		{"large exact", "bigint", "9007199254740993", false},
		{"large decimal exact", "bigint", "9007199254740993.0", false},
		{"integral exponent", "bigint", "1e3", false},
		{"exponent overflow", "bigint", "1e1000000", true},
		{"minimum", "bigint", "-9223372036854775808", false},
		{"overflow", "bigint", "9223372036854775808", true},
		{"underflow", "bigint", "-9223372036854775809", true},
		{"fraction", "bigint", "1.5", true},
		{"int32 overflow", "integer", "2147483648", true},
		{"int16 overflow", "smallint", "32768", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := normalizeValue(json.Number(tc.number), descriptor.TableColumn{ColumnType: tc.kind})
			if (err != nil) != tc.wantError {
				t.Fatalf("error=%v, wantError=%v", err, tc.wantError)
			}
		})
	}
}

func TestPrimaryKeyComponentsAreUnambiguous(t *testing.T) {
	columns := map[string]descriptor.TableColumn{
		"id": {ColumnType: "text"}, "line": {ColumnType: "integer"},
	}
	first, err := composePrimaryKey([]string{"id", "line"}, map[string]any{"id": "acme.1", "line": json.Number("23")}, columns)
	if err != nil {
		t.Fatal(err)
	}
	second, err := composePrimaryKey([]string{"id", "line"}, map[string]any{"id": "acme.12", "line": int32(3)}, columns)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("composite keys collided")
	}
	equal, err := composePrimaryKey([]string{"id", "line"}, map[string]any{"id": "acme.1", "line": int64(23)}, columns)
	if err != nil || first != equal {
		t.Fatalf("normalization mismatch: %s %s %v", first, equal, err)
	}
}
