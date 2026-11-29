package repos

import (
	"context"
	"slices"
	"strings"

	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
	"github.com/user0608/goones/errs"
	"gorm.io/gorm/clause"
)

func (r *SQLTableRepository) GetTableData(ctx context.Context, domain string, desc descriptor.TableDescriptor, syncAt int64) ([]map[string]any, error) {
	columns, err := r.GetTableColumns(ctx, desc.Table)
	if err != nil {
		return nil, err
	}
	query, args := desc.BuildSelectStatement(columns, domain, syncAt)
	var tx = r.manager.Conn(ctx)
	if tx == nil {
		return nil, errs.BadRequestDirect("Pg connection is not oppend")
	}
	var rows = []map[string]any{}
	rs := tx.Raw(query, args...).Scan(&rows)
	if rs.Error != nil {
		return nil, errs.Pgf(rs.Error)
	}
	return rows, nil
}

func (r *SQLTableRepository) InsertData(ctx context.Context, tableName string, rows []map[string]any) error {
	if len(rows) == 0 {
		return nil
	}

	db := r.manager.Conn(ctx)
	if db == nil {
		return errs.BadRequestDirect("Pg connection is not oppend")
	}

	pkColumns, err := r.GetTablePrimaryKeys(ctx, tableName)
	if err != nil {
		return err
	}

	conflictColumns := make([]clause.Column, len(pkColumns))
	for i := range pkColumns {
		conflictColumns[i] = clause.Column{Name: pkColumns[i]}
	}

	columns, err := r.GetTableColumns(ctx, tableName)
	if err != nil {
		return err
	}

	return r.manager.WithTx(ctx, func(ctx context.Context) error {
		tx := r.manager.Conn(ctx)
		for start := 0; start < len(rows); {
			updateColumns := rowColumns(rows[start])
			partialRequired := false
			for _, column := range columns {
				if strings.EqualFold(column.ColumnNotNull, "not null") &&
					!slices.Contains(updateColumns, column.ColumnName) {
					partialRequired = true
				}
			}
			if partialRequired {
				// PostgreSQL checks INSERT constraints before ON CONFLICT.
				// An existing row may legitimately omit a required column.
				key := make(map[string]any, len(pkColumns))
				for _, pk := range pkColumns {
					key[pk] = rows[start][pk]
				}
				result := tx.Table(tableName).Where(key).Updates(rows[start])
				if result.Error != nil {
					return errs.Pgf(result.Error)
				}
				if result.RowsAffected == 0 {
					if err := tx.Table(tableName).Create(rows[start]).Error; err != nil {
						return errs.Pgf(err)
					}
				}
				start++
				continue
			}
			end := start + 1
			for end < len(rows) && end-start < 100 &&
				slices.Equal(updateColumns, rowColumns(rows[end])) {
				end++
			}
			// Only equal field sets share an INSERT, avoiding implicit NULLs.
			result := tx.Clauses(clause.OnConflict{
				Columns:   conflictColumns,
				DoUpdates: clause.AssignmentColumns(updateColumns),
			}).Table(tableName).CreateInBatches(rows[start:end], 100)
			if result.Error != nil {
				return errs.Pgf(result.Error)
			}
			start = end
		}
		return nil
	})
}

func rowColumns(row map[string]any) []string {
	columns := make([]string, 0, len(row))
	for name := range row {
		columns = append(columns, name)
	}
	slices.Sort(columns)
	return columns
}
