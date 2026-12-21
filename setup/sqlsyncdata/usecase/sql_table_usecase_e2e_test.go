package usecase_test

import (
	"context"
	"fmt"
	"testing"

	connection "github.com/sfperusacdev/identitysdk/pg-connection"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/repos"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/usecase"
	"github.com/sfperusacdev/identitysdk/testdb"
	"github.com/stretchr/testify/require"
)

func TestSQLTableUsecase_SyncTable_ReturnsIncrementalRowsAndPersistsPayload(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "sync_items")
	insertSyncItem(t, ctx, storage, "sync_items", "acme.old", "old row", 10)
	insertSyncItem(t, ctx, storage, "sync_items", "acme.server", "server row", 30200)
	insertSyncItem(t, ctx, storage, "sync_items", "other.server", "other domain", 200)

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "sync_items", Columns: []string{"name"}},
	})

	res, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "sync_items",
		SyncAt:    30100,
		Payload: []map[string]any{
			{"id": "acme.client", "name": "client row"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"id"}, res.PrimaryKes)
	require.Len(t, res.Payload, 1)
	require.Equal(t, "acme.server", res.Payload[0]["id"])
	require.Equal(t, "server row", res.Payload[0]["name"])

	var saved syncItemRow
	err = storage.Conn(ctx).
		Table("sync_items").
		Select("id", "name", "sync_at").
		Where("id = ?", "acme.client").
		Scan(&saved).Error
	require.NoError(t, err)
	require.Equal(t, "acme.client", saved.ID)
	require.Equal(t, "client row", saved.Name)
	require.Positive(t, saved.SyncAt)
	require.Equal(t, saved.SyncAt, res.SyncAt)
}

func TestSQLTableUsecase_GetTablesInfoV2_ReturnsStructuredTableMetadata(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "structured_info_items")

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "structured_info_items", Columns: []string{"name"}, SinceDays: 7},
	})

	info, err := tableUsecase.GetTablesInfoV2(ctx, []string{"structured_info_items"})
	require.NoError(t, err)
	require.Len(t, info, 1)
	require.Equal(t, "structured_info_items", info[0].TableName)
	require.Equal(t, []string{"id"}, info[0].PrimaryKeys)
	require.Equal(t, []string{"deleted_at", "sync_at"}, info[0].Indexes)
	require.Equal(t, uint(7), info[0].RetentionDays)
	require.False(t, info[0].ReadyOnly)
	require.False(t, info[0].WriteOnly)
	require.Equal(t, []usecase.TableColumnInfoResponse{
		{Name: "id", Type: "text", NotNull: true},
		{Name: "name", Type: "text", NotNull: true},
		{Name: "deleted_at", Type: "bigint", NotNull: false},
		{Name: "sync_at", Type: "bigint", NotNull: true},
	}, info[0].Columns)
}

func TestSQLTableUsecase_AliasTranslatesClientNameToPhysicalTable(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "physical_sync_items")
	insertSyncItem(t, ctx, storage, "physical_sync_items", "acme.server", "server row", 200)

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "physical_sync_items", Alias: "client_items", Columns: []string{"name"}},
	})

	legacyMetadata, err := tableUsecase.GetTablesStatement(ctx, []string{"client_items"})
	require.NoError(t, err)
	require.Len(t, legacyMetadata, 1)
	require.Equal(t, "client_items", legacyMetadata[0].TableName)
	require.Contains(t, legacyMetadata[0].Script, "CREATE TABLE IF NOT EXISTS client_items(")

	structuredMetadata, err := tableUsecase.GetTablesInfoV2(ctx, []string{"client_items"})
	require.NoError(t, err)
	require.Len(t, structuredMetadata, 1)
	require.Equal(t, "client_items", structuredMetadata[0].TableName)

	result, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "client_items",
		SyncAt:    100,
		Payload: []map[string]any{
			{"id": "acme.client", "name": "client row"},
		},
	})
	require.NoError(t, err)
	require.Len(t, result.Payload, 1)
	require.Equal(t, "acme.server", result.Payload[0]["id"])

	var count int64
	require.NoError(t, storage.Conn(ctx).Table("physical_sync_items").Count(&count).Error)
	require.Equal(t, int64(2), count)
}

func TestSQLTableUsecase_ReadOnlyColumnsOnlyAffectV2Metadata(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	require.NoError(t, storage.Conn(ctx).Exec(`CREATE TABLE column_rules (
		id text NOT NULL, line integer NOT NULL, name text,
		hidden text, sync_at bigint NOT NULL, deleted_at bigint,
		PRIMARY KEY (id, line))`).Error)

	tables := usecase.TableDescriptors{{
		Table: "column_rules", Columns: []string{"name"},
		SkipPKPrefixCheckFilter: []string{"line"},
	}}
	plain := newTableUsecase(t, storage, tables)
	legacyBefore, err := plain.GetTablesStatement(ctx, []string{"column_rules"})
	require.NoError(t, err)
	tables[0].ReadOnlyColumns = []string{
		"NAME", "name", "ID", "line", "hidden", "missing", "sync_at", "deleted_at",
	}
	configured := newTableUsecase(t, storage, tables)
	legacyAfter, err := configured.GetTablesStatement(ctx, []string{"column_rules"})
	require.NoError(t, err)
	require.Equal(t, legacyBefore, legacyAfter)

	info, err := configured.GetTablesInfoV2(ctx, []string{"column_rules"})
	require.NoError(t, err)
	require.Equal(t, []usecase.TableColumnInfoResponse{
		{Name: "id", Type: "text", NotNull: true},
		{Name: "line", Type: "integer", NotNull: true},
		{Name: "name", Type: "text", ReadOnly: true},
		{Name: "sync_at", Type: "bigint", NotNull: true, ReadOnly: true},
		{Name: "deleted_at", Type: "bigint", ReadOnly: true},
	}, info[0].Columns)

	// Old clients can still supply these columns; an omitted field is preserved.
	_, err = configured.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "column_rules",
		Payload:   []map[string]any{{"id": "acme.row", "line": 1, "name": "server"}},
	})
	require.NoError(t, err)
	_, err = configured.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "column_rules",
		Payload:   []map[string]any{{"id": "acme.row", "line": 1}},
	})
	require.NoError(t, err)
	var name string
	require.NoError(t, storage.Conn(ctx).Raw(
		"SELECT name FROM column_rules WHERE id = ? AND line = 1", "acme.row",
	).Scan(&name).Error)
	require.Equal(t, "server", name)
}

func TestNewSQLTableUsecase_RejectsPublicNameCollisions(t *testing.T) {
	_, err := usecase.NewSQLTableUsecase(usecase.TableDescriptors{
		{Table: "physical_one", Alias: "shared_name"},
		{Table: "physical_two", Alias: "SHARED_NAME"},
	}, nil)
	require.ErrorContains(t, err, "nombre público de tabla duplicado")
}

func TestNewSQLTableUsecase_RejectsAliasCollisionWithDefaultPublicName(t *testing.T) {
	_, err := usecase.NewSQLTableUsecase(usecase.TableDescriptors{
		{Table: "physical_one", Alias: "shared_name"},
		{Table: "shared_name"},
	}, nil)
	require.ErrorContains(t, err, "nombre público de tabla duplicado")
}

func TestSQLTableUsecase_SyncTable_DoesNotReturnIncomingRows(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "sync_dedup_items")
	insertSyncItem(t, ctx, storage, "sync_dedup_items", "acme.item", "server version", 200)

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "sync_dedup_items", Columns: []string{"name"}},
	})

	res, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "sync_dedup_items",
		SyncAt:    100,
		Payload: []map[string]any{
			{"id": "acme.item", "name": "client version"},
		},
	})
	require.NoError(t, err)
	require.Empty(t, res.Payload)

	var saved syncItemRow
	err = storage.Conn(ctx).
		Table("sync_dedup_items").
		Select("id", "name", "sync_at").
		Where("id = ?", "acme.item").
		Scan(&saved).Error
	require.NoError(t, err)
	require.Equal(t, "client version", saved.Name)
	require.Greater(t, saved.SyncAt, int64(200))
}

func TestSQLTableUsecase_SyncTable_WriteOnlyDoesNotReturnServerRows(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "write_only_items")
	insertSyncItem(t, ctx, storage, "write_only_items", "acme.server", "server row", 1)

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "write_only_items", Columns: []string{"name"}, WriteOnly: true},
	})

	info, err := tableUsecase.GetTablesStatement(ctx, []string{"write_only_items"})
	require.NoError(t, err)
	require.Len(t, info, 1)
	require.True(t, info[0].WriteOnly)
	require.False(t, info[0].ReadyOnly)

	res, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "write_only_items",
		SyncAt:    0,
		Payload: []map[string]any{
			{"id": "acme.client", "name": "client row"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"id"}, res.PrimaryKes)
	require.Empty(t, res.Payload)

	var count int64
	err = storage.Conn(ctx).Table("write_only_items").Count(&count).Error
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestSQLTableUsecase_SyncTable_ReadOnlyBlocksPayload(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "read_only_items")

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "read_only_items", Columns: []string{"name"}, ReadOnly: true},
	})

	_, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "read_only_items",
		SyncAt:    0,
		Payload: []map[string]any{
			{"id": "acme.client", "name": "client row"},
		},
	})
	require.Error(t, err)

	var count int64
	err = storage.Conn(ctx).Table("read_only_items").Count(&count).Error
	require.NoError(t, err)
	require.Equal(t, int64(0), count)
}

func TestSQLTableUsecase_SyncTable_ReadOnlyAllowsPull(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "read_only_pull_items")
	insertSyncItem(t, ctx, storage, "read_only_pull_items", "acme.server", "server row", 200)

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "read_only_pull_items", Columns: []string{"name"}, ReadOnly: true},
	})

	res, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "read_only_pull_items",
		SyncAt:    100,
	})
	require.NoError(t, err)
	require.Len(t, res.Payload, 1)
	require.Equal(t, "acme.server", res.Payload[0]["id"])
}

func TestSQLTableUsecase_SyncTable_ReadOnlyUsesConfiguredPrimaryKeys(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createReadOnlyItemsTable(t, ctx, storage, "readonly_configured_pk_items")
	insertSyncItem(t, ctx, storage, "readonly_configured_pk_items", "acme.server", "server row", 200)

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "readonly_configured_pk_items", Columns: []string{"name"}, ReadOnly: true, PrimaryKeys: []string{"id"}},
	})

	res, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "readonly_configured_pk_items",
		SyncAt:    100,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"id"}, res.PrimaryKes)
	require.Len(t, res.Payload, 1)
	require.Equal(t, "acme.server", res.Payload[0]["id"])
}

func TestSQLTableUsecase_SyncTable_RejectsConfiguredPrimaryKeysOnWritableTable(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "writable_configured_pk_items")

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "writable_configured_pk_items", Columns: []string{"name"}, PrimaryKeys: []string{"id"}},
	})

	_, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "writable_configured_pk_items",
		SyncAt:    100,
	})
	require.Error(t, err)
}

func TestSQLTableUsecase_SyncTable_RejectsPayloadOutsideDomain(t *testing.T) {
	ctx := context.Background()
	storage := testdb.NewPostgresStorage(t, nil)
	createSyncItemsTable(t, ctx, storage, "scope_items")

	tableUsecase := newTableUsecase(t, storage, usecase.TableDescriptors{
		{Table: "scope_items", Columns: []string{"name"}},
	})

	_, err := tableUsecase.SyncTable(ctx, "acme", usecase.TableSyncRequest{
		TableName: "scope_items",
		SyncAt:    0,
		Payload: []map[string]any{
			{"id": "other.client", "name": "client row"},
		},
	})
	require.Error(t, err)

	var count int64
	err = storage.Conn(ctx).Table("scope_items").Count(&count).Error
	require.NoError(t, err)
	require.Equal(t, int64(0), count)
}

type syncItemRow struct {
	ID     string `gorm:"column:id"`
	Name   string `gorm:"column:name"`
	SyncAt int64  `gorm:"column:sync_at"`
}

func newTableUsecase(
	t *testing.T,
	storage connection.StorageManager,
	descriptors usecase.TableDescriptors,
) *usecase.SQLTableUsecase {
	t.Helper()

	tableUsecase, err := usecase.NewSQLTableUsecase(
		descriptors,
		repos.NewSQLTableRepository(storage),
	)
	require.NoError(t, err)
	return tableUsecase
}

func createSyncItemsTable(t *testing.T, ctx context.Context, storage connection.StorageManager, table string) {
	t.Helper()

	err := storage.Conn(ctx).Exec(fmt.Sprintf(`
		CREATE TABLE %s (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			deleted_at BIGINT,
			sync_at BIGINT NOT NULL
		)
	`, table)).Error
	require.NoError(t, err)
}

func createReadOnlyItemsTable(t *testing.T, ctx context.Context, storage connection.StorageManager, table string) {
	t.Helper()

	err := storage.Conn(ctx).Exec(fmt.Sprintf(`
		CREATE TABLE %s (
			id TEXT NOT NULL,
			name TEXT NOT NULL,
			sync_at BIGINT NOT NULL
		)
	`, table)).Error
	require.NoError(t, err)
}

func insertSyncItem(
	t *testing.T,
	ctx context.Context,
	storage connection.StorageManager,
	table string,
	id string,
	name string,
	syncAt int64,
) {
	t.Helper()

	err := storage.Conn(ctx).Exec(
		fmt.Sprintf(`INSERT INTO %s (id, name, sync_at) VALUES (?, ?, ?)`, table),
		id,
		name,
		syncAt,
	).Error
	require.NoError(t, err)
}
