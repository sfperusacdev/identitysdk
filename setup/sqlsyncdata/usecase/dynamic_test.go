package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/repos"
)

type resolveFunc func(context.Context, string) (descriptor.TableDescriptor, error)

func (f resolveFunc) ResolveTable(ctx context.Context, name string) (descriptor.TableDescriptor, error) {
	return f(ctx, name)
}

func TestDynamicResolverReceivesContextAndResolvesEveryRequest(t *testing.T) {
	ctx := t.Context()
	calls := 0
	resolver := resolveFunc(func(got context.Context, name string) (descriptor.TableDescriptor, error) {
		if got != ctx || name != "items" {
			t.Fatal("resolver did not receive request context/name")
		}
		calls++
		return descriptor.TableDescriptor{Table: "tenant.items", Alias: name}, nil
	})
	u := NewDynamicSQLTableUsecase(resolver, repos.NewSQLTableRepository(nil))
	for range 2 {
		d, err := u.getDescriptor(ctx, "items")
		if err != nil || d.Table != "tenant.items" {
			t.Fatalf("unexpected descriptor: %v, %v", d, err)
		}
	}
	if calls != 2 {
		t.Fatal("dynamic resolution was cached")
	}
}

func TestDynamicResolverRejectsBeforeMetadataAccess(t *testing.T) {
	denied := errors.New("access denied")
	for _, result := range []struct {
		name string
		desc descriptor.TableDescriptor
		err  error
	}{
		{name: "denied", err: denied},
		{name: "wrong alias", desc: descriptor.TableDescriptor{Table: "other"}},
	} {
		t.Run(result.name, func(t *testing.T) {
			resolver := resolveFunc(func(context.Context, string) (descriptor.TableDescriptor, error) {
				return result.desc, result.err
			})
			u := NewDynamicSQLTableUsecase(resolver, repos.NewSQLTableRepository(nil))
			_, err := u.GetTablesInfoV2(t.Context(), []string{"items"})
			if err == nil || (result.err != nil && !errors.Is(err, denied)) {
				t.Fatalf("expected resolver rejection, got %v", err)
			}
			_, err = u.SyncTable(t.Context(), "tenant", TableSyncRequest{TableName: "items"})
			if err == nil {
				t.Fatal("sync bypassed resolver rejection")
			}
		})
	}
}
