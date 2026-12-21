package descriptor

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/user0608/goones/errs"
)

type TableDescriptor struct {
	// Physical name of the table in the database
	Table string `gorm:"primaryKey"`

	// Optional name exposed to synchronization clients. Defaults to Table.
	Alias string

	// Columns allowed for reading / synchronization
	Columns []string

	// Columns omitted from client uploads. Primary keys are always writable.
	ReadOnlyColumns []string

	// Primary key prefixes that are exempt from the prefix validation rule %s
	SkipPKPrefixCheckFilter []string

	// Optional primary keys used only for read-only synchronized tables.
	PrimaryKeys []string

	// Number of days back from now to start synchronization
	// Only used when FullSync is false
	// If the value is 0, the entire historical dataset is synchronized

	// SyncDelay time.Duration
	// Time subtracted from the last synchronization checkpoint
	// Used to re-read a small overlap window and avoid missing recent changes
	SinceDays uint

	// Indicates whether synchronization must be full
	// When true, it takes precedence over SinceDays

	FullSync bool

	ReadOnly bool

	WriteOnly bool
}

// PublicName returns the name used by synchronization clients.
func (td TableDescriptor) PublicName() string {
	if alias := strings.TrimSpace(td.Alias); alias != "" {
		return alias
	}
	return td.Table
}

func (td TableDescriptor) StartSyncAt() time.Time {
	if td.SinceDays == 0 {
		return time.Unix(0, 0).UTC()

	}
	return time.Now().AddDate(0, 0, -int(td.SinceDays))
}

var defaultColumnNames = []string{
	"created_at",
	"created_by",
	"updated_at",
	"updated_by",
	"deleted_at",
	"sync_at",
}

const primaryKeyKeyword = "primary key"

type TableColumn struct {
	ColumnName    string
	ColumnType    string
	ColumnNotNull string
	Contype       string
}

func (tc TableColumn) IsPrimaryKey() bool {
	return strings.ToLower(strings.TrimSpace(tc.Contype)) == primaryKeyKeyword
}

func (td TableDescriptor) PrimaryKeyColumns(tableColumns []TableColumn) []string {
	if len(td.PrimaryKeys) > 0 {
		return normalizeNames(td.PrimaryKeys)
	}

	var primaryKeys []string
	for _, col := range tableColumns {
		if col.IsPrimaryKey() {
			primaryKeys = append(primaryKeys, strings.ToLower(col.ColumnName))
		}
	}
	return primaryKeys
}

func (tc TableDescriptor) IsReadyOnly(tableColumns []TableColumn) bool {
	if tc.ReadOnly || tc.FullSync {
		return true
	}
	for _, col := range tableColumns {
		if col.ColumnName == "deleted_at" {
			return false
		}
	}
	return true
}

func (td TableDescriptor) BuildCreateTableStatement(tableColumns []TableColumn) string {
	var builder strings.Builder

	tableName := td.PublicName()
	fmt.Fprintf(&builder, "CREATE TABLE IF NOT EXISTS %s(", tableName)

	allowedColumns := append([]string{}, td.Columns...)
	allowedColumns = append(allowedColumns, defaultColumnNames...)

	primaryKeys := td.PrimaryKeyColumns(tableColumns)
	columnCount := 0

	var hasSyncedAt bool
	var hasDeletedAt bool

	for _, col := range tableColumns {
		columnName := strings.ToLower(col.ColumnName)
		isPrimaryKey := slices.Contains(primaryKeys, columnName)
		if !isPrimaryKey && !slices.Contains(allowedColumns, columnName) {
			continue
		}

		switch columnName {
		case "sync_at":
			hasSyncedAt = true
		case "deleted_at":
			hasDeletedAt = true
		}

		if columnCount > 0 {
			builder.WriteString(", ")
		}
		columnCount++

		builder.WriteString(columnName)
		builder.WriteByte(' ')

		columnType := NormalizeColumnType(col.ColumnType)
		builder.WriteString(columnType)

		if strings.TrimSpace(col.ColumnNotNull) != "null" {
			builder.WriteByte(' ')
			builder.WriteString(col.ColumnNotNull)
		}

		if isPrimaryKey {
			continue
		}

		// if col.Contype != "" {
		// 	builder.WriteByte(' ')
		// 	builder.WriteString(col.Contype)
		// }
	}

	if len(primaryKeys) > 0 {
		builder.WriteString(", PRIMARY KEY(")
		builder.WriteString(strings.Join(primaryKeys, ", "))
		builder.WriteString(")")
	}

	builder.WriteByte(')')
	if hasDeletedAt {
		fmt.Fprintf(&builder, "; CREATE INDEX IF NOT EXISTS idx_%s_deleted_at ON %s(deleted_at)", tableName, tableName)
	}
	if hasSyncedAt {
		fmt.Fprintf(&builder, "; CREATE INDEX IF NOT EXISTS idx_%s_sync_at ON %s(sync_at)", tableName, tableName)
	}
	return builder.String()
}

func NormalizeColumnType(columnType string) string {
	switch {
	case strings.HasPrefix(columnType, "character varying"):
		return "TEXT"
	case strings.HasPrefix(columnType, "numeric"):
		return "REAL"
	default:
		return columnType
	}
}

func (td TableDescriptor) BuildSelectStatement(tableColumns []TableColumn, domain string, syncAt int64) (string, []any) {
	var builder strings.Builder

	fmt.Fprintf(&builder, "SELECT ")

	allowedColumns := append([]string{}, td.Columns...)
	allowedColumns = append(allowedColumns, defaultColumnNames...)

	columnCount := 0
	primaryKeys := td.PrimaryKeyColumns(tableColumns)
	var scopedPrimaryKeys []string
	for _, col := range tableColumns {
		columnName := strings.ToLower(col.ColumnName)
		isPrimaryKey := slices.Contains(primaryKeys, columnName)
		if !isPrimaryKey &&
			!slices.Contains(allowedColumns, columnName) {
			continue
		}

		if isPrimaryKey &&
			!slices.Contains(td.SkipPKPrefixCheckFilter, columnName) {
			scopedPrimaryKeys = append(scopedPrimaryKeys, columnName)
		}

		if columnCount > 0 {
			builder.WriteString(", ")
		}
		columnCount++

		builder.WriteString(columnName)
	}

	fmt.Fprintf(&builder, " FROM %s", td.Table)
	var where []string
	var whereArgs = []any{}

	if len(scopedPrimaryKeys) > 0 {
		for _, p := range scopedPrimaryKeys {
			where = append(where, fmt.Sprintf("%s LIKE ?", p))
			whereArgs = append(whereArgs, fmt.Sprintf("%s.%%", domain))
		}
	}

	if !td.FullSync {
		where = append(where, "sync_at >= ?")
		// Bounded overlap for transactions that commit after the previous read.
		whereArgs = append(whereArgs, syncAt-30_000)
	}

	qry := builder.String()
	if len(where) > 0 {
		qry = fmt.Sprintf("%s WHERE %s", qry, strings.Join(where, " AND "))
	}

	return qry, whereArgs
}

func (td TableDescriptor) ValidateDownload(columns []TableColumn) error {
	if td.FullSync && td.WriteOnly {
		return errs.BadRequestf("la tabla FullSync %s no puede ser write-only", td.PublicName())
	}
	if td.FullSync || td.WriteOnly {
		return nil
	}
	for _, column := range columns {
		if column.ColumnName == "sync_at" {
			return nil
		}
	}
	return errs.BadRequestf("la tabla incremental %s requiere sync_at", td.PublicName())
}

func normalizeNames(names []string) []string {
	result := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || slices.Contains(result, name) {
			continue
		}
		result = append(result, name)
	}
	return result
}

func (td TableDescriptor) ValidateScope(
	record map[string]any,
	primaryKeys []string,
	domain string,
) error {
	prefix := domain + "."
	for _, pk := range primaryKeys {
		pk = strings.ToLower(pk)

		if slices.Contains(td.SkipPKPrefixCheckFilter, pk) {
			continue
		}

		value, exists := record[pk]
		if !exists {
			return fmt.Errorf("falta el campo obligatorio de la clave: %s", pk)
		}

		strVal, ok := value.(string)
		if !ok {
			return fmt.Errorf("el campo %s debe ser string para validar el dominio", pk)
		}

		if !strings.HasPrefix(strVal, prefix) {
			return fmt.Errorf("el valor de %s no pertenece al dominio %q", pk, domain)
		}
	}
	return nil
}
