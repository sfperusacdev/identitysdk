package repos

import (
	"github.com/sfperusacdev/identitysdk/helpers/staticstore"
	connection "github.com/sfperusacdev/identitysdk/pg-connection"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
)

type SQLTableRepository struct {
	manager connection.StorageManager
	cache   *staticstore.StaticStore[string, []descriptor.TableColumn]
}

// WithoutMetadataCache returns a repository for tables whose schema can change at runtime.
func (r *SQLTableRepository) WithoutMetadataCache() *SQLTableRepository {
	return &SQLTableRepository{manager: r.manager}
}

func NewSQLTableRepository(manager connection.StorageManager) *SQLTableRepository {
	return &SQLTableRepository{
		manager: manager,
		cache:   staticstore.New[string, []descriptor.TableColumn](),
	}
}
