package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"github.com/sfperusacdev/identitysdk"
	"github.com/user0608/goones/errs"
)

type TableSyncRequest struct {
	TableName string           `json:"table_name"`
	SyncAt    int64            `json:"sync_at"`
	Payload   []map[string]any `json:"payload"`
}

type TableSyncResponse struct {
	SyncAt     int64            `json:"sync_at"`
	PrimaryKes []string         `json:"identifiers"`
	Payload    []map[string]any `json:"payload"`
}

func (s *SQLTableUsecase) composePrimaryKey(tableName string, primaryKeys []string, record map[string]any) string {
	var keyBuilder strings.Builder

	for _, pk := range primaryKeys {
		value, exists := record[pk]
		if !exists {
			slog.Error("failed to compose primary key",
				"table", tableName,
				"primary_keys", strings.Join(primaryKeys, ","),
				"missing_key", pk,
			)
			return ""
		}

		switch v := value.(type) {
		case string:
			keyBuilder.WriteString(v)
		case int:
			keyBuilder.WriteString(strconv.Itoa(v))
		case int64:
			keyBuilder.WriteString(strconv.FormatInt(v, 10))
		case float64:
			keyBuilder.WriteString(strconv.FormatFloat(v, 'f', -1, 64))
		case bool:
			keyBuilder.WriteString(strconv.FormatBool(v))
		default:
			fmt.Fprintf(&keyBuilder, "%v", v)
		}
	}

	return keyBuilder.String()
}

func (s *SQLTableUsecase) SyncTable(ctx context.Context, domain string, req TableSyncRequest) (*TableSyncResponse, error) {
	nowMillis := identitysdk.SyncTimestamp()
	if req.SyncAt < 0 {
		return nil, errs.BadRequestf("sync_at no puede ser negativo")
	}

	desc, err := s.getDescriptor(req.TableName)
	if err != nil {
		return nil, err
	}

	tableColumns, err := s.repository.GetTableColumns(ctx, desc.Table)
	if err != nil {
		return nil, err
	}

	var isReadyOnly = desc.IsReadyOnly(tableColumns)
	if err := desc.ValidateDownload(tableColumns); err != nil {
		return nil, err
	}
	if len(desc.PrimaryKeys) > 0 && !isReadyOnly {
		return nil, errs.BadRequestf(
			"primary keys configuradas solo se permiten en tablas de solo lectura: %s",
			req.TableName,
		)
	}

	primaryKeys := desc.PrimaryKeyColumns(tableColumns)
	if len(desc.PrimaryKeys) == 0 {
		primaryKeys, err = s.repository.GetTablePrimaryKeys(ctx, desc.Table)
		if err != nil {
			return nil, err
		}
	}
	if err := validatePrimaryKeysExist(desc.Table, primaryKeys, tableColumns); err != nil {
		return nil, err
	}

	if isReadyOnly && len(req.Payload) > 0 {
		return nil, errs.BadRequestf(
			"la tabla %s es de solo lectura y no permite operaciones de escritura",
			desc.PublicName(),
		)
	}

	existingRows := []map[string]any{}
	if !desc.WriteOnly {
		var err error
		existingRows, err = s.repository.GetTableData(ctx, domain, *desc, req.SyncAt)
		if err != nil {
			return nil, err
		}
	}

	incomingKeySet := make(map[string]struct{}, len(req.Payload))
	for i := range req.Payload {
		for name, value := range req.Payload[i] {
			found := false
			for _, column := range tableColumns {
				if name != column.ColumnName {
					continue
				}
				found = true
				if value == nil && strings.EqualFold(column.ColumnNotNull, "not null") {
					return nil, errs.BadRequestf("fila %d: %s no permite null", i, name)
				}
				break
			}
			if !found {
				return nil, errs.BadRequestf("fila %d: columna desconocida %s", i, name)
			}
		}
		for _, pk := range primaryKeys {
			value := req.Payload[i][pk]
			switch value.(type) {
			case string, int, int32, int64, float64:
				if value == "" {
					return nil, errs.BadRequestf("fila %d: clave %s vacía", i, pk)
				}
			default:
				return nil, errs.BadRequestf("fila %d: clave %s ausente o inválida", i, pk)
			}
			for _, column := range tableColumns {
				if column.ColumnName != pk {
					continue
				}
				switch column.ColumnType {
				case "smallint", "integer", "bigint":
					switch number := value.(type) {
					case int, int32, int64:
					case float64:
						if math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number {
							return nil, errs.BadRequestf("fila %d: clave %s debe ser entera", i, pk)
						}
					default:
						return nil, errs.BadRequestf("fila %d: clave %s debe ser entera", i, pk)
					}
				case "text", "character varying", "uuid":
					if _, ok := value.(string); !ok {
						return nil, errs.BadRequestf("fila %d: clave %s debe ser texto", i, pk)
					}
				}
			}
		}
		if err := desc.ValidateScope(req.Payload[i], primaryKeys, domain); err != nil {
			return nil, errs.BadRequestf("fila %d: %v", i, err)
		}
		id := s.composePrimaryKey(req.TableName, primaryKeys, req.Payload[i])
		incomingKeySet[id] = struct{}{}

		req.Payload[i]["sync_at"] = nowMillis

	}

	if err := s.repository.InsertData(ctx, desc.Table, req.Payload); err != nil {
		return nil, err
	}

	rowsToReturn := make([]map[string]any, 0, len(existingRows))
	for _, row := range existingRows {
		id := s.composePrimaryKey(req.TableName, primaryKeys, row)
		if _, exists := incomingKeySet[id]; exists {
			continue
		}
		rowsToReturn = append(rowsToReturn, row)
	}

	return &TableSyncResponse{
		SyncAt:     nowMillis,
		PrimaryKes: primaryKeys,
		Payload:    rowsToReturn,
	}, nil
}
