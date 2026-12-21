package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/repos"
	"github.com/sfperusacdev/identitysdk/utils/list"
	"github.com/user0608/goones/errs"
)

type TableDescriptors []descriptor.TableDescriptor

// DescriptorResolver resolves a public table name in the authenticated context.
// Implementations own authorization and must return only trusted table descriptors.
type DescriptorResolver interface {
	ResolveTable(context.Context, string) (descriptor.TableDescriptor, error)
}

type SQLTableUsecase struct {
	descriptors []descriptor.TableDescriptor
	repository  *repos.SQLTableRepository
	resolver    DescriptorResolver
}

// NewDynamicSQLTableUsecase uses request-scoped descriptors without caching columns.
func NewDynamicSQLTableUsecase(resolver DescriptorResolver, repository *repos.SQLTableRepository) *SQLTableUsecase {
	return &SQLTableUsecase{resolver: resolver, repository: repository.WithoutMetadataCache()}
}

func NewSQLTableUsecase(descriptors TableDescriptors, repository *repos.SQLTableRepository) (*SQLTableUsecase, error) {
	publicNames := make(map[string]string, len(descriptors))
	for _, desc := range descriptors {
		publicName := desc.PublicName()
		collisionKey := strings.ToLower(strings.TrimSpace(publicName))
		if previous, exists := publicNames[collisionKey]; exists {
			return nil, fmt.Errorf("nombre público de tabla duplicado %q (tablas físicas %q y %q)", publicName, previous, desc.Table)
		}
		publicNames[collisionKey] = desc.Table
	}
	return &SQLTableUsecase{
		descriptors: descriptors,
		repository:  repository,
	}, nil
}

type TableInfoResponse struct {
	FullSync      bool   `json:"full_sync"`
	TableName     string `json:"table_name"`
	Script        string `json:"script"`
	StartSync     int64  `json:"start_sync"`
	RetentionDays uint   `json:"retention_days"`
	ReadyOnly     bool   `json:"read_only"`
	WriteOnly     bool   `json:"write_only"`
}

type TableColumnInfoResponse struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	NotNull  bool   `json:"not_null"`
	ReadOnly bool   `json:"read_only"`
}

type TableInfoV2Response struct {
	FullSync      bool                      `json:"full_sync"`
	TableName     string                    `json:"table_name"`
	Columns       []TableColumnInfoResponse `json:"columns"`
	PrimaryKeys   []string                  `json:"primary_keys"`
	Indexes       []string                  `json:"indexes"`
	StartSync     int64                     `json:"start_sync"`
	RetentionDays uint                      `json:"retention_days"`
	ReadyOnly     bool                      `json:"read_only"`
	WriteOnly     bool                      `json:"write_only"`
}

func (s *SQLTableUsecase) getDescriptor(ctx context.Context, tableName string) (*descriptor.TableDescriptor, error) {
	if s.resolver != nil {
		desc, err := s.resolver.ResolveTable(ctx, tableName)
		if err != nil {
			return nil, err
		}
		if desc.PublicName() != tableName {
			return nil, errs.BadRequestf("nombre público incorrecto para %s", tableName)
		}
		return &desc, nil
	}
	for _, d := range s.descriptors {
		if d.PublicName() == tableName {
			return &d, nil
		}
	}
	return nil, errs.BadRequestf("la tabla [%s] no existe o no está registrada", tableName)
}

func (s *SQLTableUsecase) GetTablesStatement(ctx context.Context, tables []string) ([]TableInfoResponse, error) {
	tables = list.NonZeroUniques(tables)
	if len(tables) == 0 {
		return []TableInfoResponse{}, nil
	}
	var tablescript = make([]TableInfoResponse, 0, len(tables))
	for _, table := range tables {
		desc, err := s.getDescriptor(ctx, table)
		if err != nil {
			return nil, err
		}
		columns, err := s.repository.GetTableColumns(ctx, desc.Table)
		if err != nil {
			return nil, err
		}
		var isReadyOnly = desc.IsReadyOnly(columns)
		if err := desc.ValidateDownload(columns); err != nil {
			return nil, err
		}
		if len(desc.PrimaryKeys) > 0 && !isReadyOnly {
			return nil, errs.BadRequestf(
				"primary keys configuradas solo se permiten en tablas de solo lectura: %s",
				table,
			)
		}
		if err := validatePrimaryKeysExist(table, desc.PrimaryKeyColumns(columns), columns); err != nil {
			return nil, err
		}
		tablescript = append(tablescript, TableInfoResponse{
			FullSync:      desc.FullSync,
			TableName:     desc.PublicName(),
			Script:        desc.BuildCreateTableStatement(columns),
			StartSync:     desc.StartSyncAt().UnixMilli(),
			RetentionDays: desc.SinceDays,
			ReadyOnly:     isReadyOnly,
			WriteOnly:     desc.WriteOnly,
		})
	}
	return tablescript, nil
}

func (s *SQLTableUsecase) GetTablesInfoV2(ctx context.Context, tables []string) ([]TableInfoV2Response, error) {
	tables = list.NonZeroUniques(tables)
	if len(tables) == 0 {
		return []TableInfoV2Response{}, nil
	}

	result := make([]TableInfoV2Response, 0, len(tables))
	for _, table := range tables {
		desc, err := s.getDescriptor(ctx, table)
		if err != nil {
			return nil, err
		}
		columns, err := s.repository.GetTableColumns(ctx, desc.Table)
		if err != nil {
			return nil, err
		}

		readOnly := desc.IsReadyOnly(columns)
		if err := desc.ValidateDownload(columns); err != nil {
			return nil, err
		}
		primaryKeys := desc.PrimaryKeyColumns(columns)
		if len(desc.PrimaryKeys) > 0 && !readOnly {
			return nil, errs.BadRequestf(
				"primary keys configuradas solo se permiten en tablas de solo lectura: %s",
				table,
			)
		}
		if err := validatePrimaryKeysExist(table, primaryKeys, columns); err != nil {
			return nil, err
		}

		allowed := append(append([]string{}, desc.Columns...), "created_at", "created_by", "updated_at", "updated_by", "deleted_at", "sync_at")
		columnInfo := make([]TableColumnInfoResponse, 0, len(columns))
		indexes := make([]string, 0, 2)
		for _, column := range columns {
			name := strings.ToLower(column.ColumnName)
			isPrimaryKey := false
			for _, primaryKey := range primaryKeys {
				if strings.EqualFold(primaryKey, name) {
					isPrimaryKey = true
					break
				}
			}
			included := isPrimaryKey
			if !included {
				for _, allowedColumn := range allowed {
					if strings.EqualFold(allowedColumn, name) {
						included = true
						break
					}
				}
			}
			if !included {
				continue
			}

			columnReadOnly := false
			if !isPrimaryKey {
				for _, readOnlyColumn := range desc.ReadOnlyColumns {
					if strings.EqualFold(readOnlyColumn, name) {
						columnReadOnly = true
						break
					}
				}
			}
			columnInfo = append(columnInfo, TableColumnInfoResponse{
				Name:     name,
				Type:     descriptor.NormalizeColumnType(column.ColumnType),
				NotNull:  strings.TrimSpace(strings.ToLower(column.ColumnNotNull)) != "null",
				ReadOnly: columnReadOnly,
			})
			if name == "deleted_at" || name == "sync_at" {
				indexes = append(indexes, name)
			}
		}

		result = append(result, TableInfoV2Response{
			FullSync:      desc.FullSync,
			TableName:     desc.PublicName(),
			Columns:       columnInfo,
			PrimaryKeys:   primaryKeys,
			Indexes:       indexes,
			StartSync:     desc.StartSyncAt().UnixMilli(),
			RetentionDays: desc.SinceDays,
			ReadyOnly:     readOnly,
			WriteOnly:     desc.WriteOnly,
		})
	}
	return result, nil
}

func validatePrimaryKeysExist(tableName string, primaryKeys []string, columns []descriptor.TableColumn) error {
	for _, pk := range primaryKeys {
		found := false
		for _, col := range columns {
			if strings.EqualFold(col.ColumnName, pk) {
				found = true
				break
			}
		}
		if !found {
			return errs.BadRequestf(
				"primary key configurada no existe en la tabla %s: %s",
				tableName,
				pk,
			)
		}
	}
	return nil
}
