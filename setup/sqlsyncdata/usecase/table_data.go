package usecase

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/sfperusacdev/identitysdk"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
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

func (r *TableSyncRequest) UnmarshalJSON(data []byte) error {
	type request TableSyncRequest
	var decoded request
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*r = TableSyncRequest(decoded)
	return nil
}

func composePrimaryKey(primaryKeys []string, record map[string]any, columns map[string]descriptor.TableColumn) (string, error) {
	components := make([]any, len(primaryKeys))
	for i, pk := range primaryKeys {
		value, err := normalizeValue(record[pk], columns[pk])
		if err != nil || value == nil || value == "" {
			return "", errs.BadRequestf("clave %s ausente o inválida", pk)
		}
		switch value.(type) {
		case string, int64, bool, float64:
		default:
			return "", errs.BadRequestf("clave %s inválida", pk)
		}
		components[i] = value
	}
	encoded, err := json.Marshal(components)
	if err != nil {
		return "", errs.BadRequestf("clave inválida: %v", err)
	}
	return string(encoded), nil
}

func (s *SQLTableUsecase) SyncTable(ctx context.Context, domain string, req TableSyncRequest) (*TableSyncResponse, error) {
	nowMillis := identitysdk.SyncTimestamp()
	if req.SyncAt < 0 {
		return nil, errs.BadRequestf("sync_at no puede ser negativo")
	}

	desc, err := s.getDescriptor(ctx, req.TableName)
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

	columns := make(map[string]descriptor.TableColumn, len(tableColumns))
	for _, column := range tableColumns {
		columns[column.ColumnName] = column
	}
	incomingKeySet := make(map[string]struct{}, len(req.Payload))
	for i := range req.Payload {
		for name, value := range req.Payload[i] {
			column, found := columns[name]
			if !found {
				return nil, errs.BadRequestf("fila %d: columna desconocida %s", i, name)
			}
			normalized, err := normalizeValue(value, column)
			if err != nil {
				return nil, errs.BadRequestf("fila %d, columna %s: %v", i, name, err)
			}
			req.Payload[i][name] = normalized
		}
		id, err := composePrimaryKey(primaryKeys, req.Payload[i], columns)
		if err != nil {
			return nil, err
		}
		if err := desc.ValidateScope(req.Payload[i], primaryKeys, domain); err != nil {
			return nil, errs.BadRequestf("fila %d: %v", i, err)
		}
		if _, duplicate := incomingKeySet[id]; duplicate {
			return nil, errs.BadRequestf("clave duplicada en el payload")
		}
		incomingKeySet[id] = struct{}{}

		req.Payload[i]["sync_at"] = nowMillis

	}

	if err := s.repository.InsertData(ctx, desc.Table, req.Payload); err != nil {
		return nil, err
	}

	rowsToReturn := make([]map[string]any, 0, len(existingRows))
	for _, row := range existingRows {
		id, err := composePrimaryKey(primaryKeys, row, columns)
		if err != nil {
			return nil, err
		}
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
