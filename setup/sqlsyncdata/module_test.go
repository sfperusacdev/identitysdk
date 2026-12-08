package sqlsyncdata

import (
	"context"
	"errors"
	"testing"

	"github.com/sfperusacdev/identitysdk/httpapi"
	connection "github.com/sfperusacdev/identitysdk/pg-connection"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
	"go.uber.org/fx"
)

type testDependency struct{}
type testResolver struct{}

func (*testResolver) ResolveTable(context.Context, string) (descriptor.TableDescriptor, error) {
	return descriptor.TableDescriptor{}, errors.New("not registered")
}

func TestConfiguredModulesCoexist(t *testing.T) {
	for _, withDefault := range []bool{false, true} {
		t.Run(map[bool]string{false: "empty-prefix", true: "default-and-two-custom"}[withDefault], func(t *testing.T) {
			calls := 0
			provider := func(*testDependency) *testResolver {
				calls++
				return &testResolver{}
			}
			var paths []string
			type routesIn struct {
				fx.In
				Routes []httpapi.Route `group:"http-routes"`
			}
			options := []fx.Option{
				fx.NopLogger,
				fx.Provide(func() connection.StorageManager { return nil }),
				fx.Supply(&testDependency{}),
				fx.Invoke(func(in routesIn) {
					for _, route := range in.Routes {
						paths = append(paths, route.GetPath())
					}
				}),
			}
			if withDefault {
				options = append(options, LoadModule(),
					LoadConfiguredModule(Config{PathPrefix: "/one/", Resolver: provider}),
					LoadConfiguredModule(Config{PathPrefix: "two", Resolver: provider}))
			} else {
				options = append(options, LoadConfiguredModule(Config{Resolver: provider}))
			}
			app := fx.New(options...)
			if err := app.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := app.Stop(context.Background()); err != nil {
					t.Error(err)
				}
			})
			prefixes := []string{""}
			wantCalls := 1
			if withDefault {
				prefixes = append(prefixes, "/one", "/two")
				wantCalls = 2
			}
			counts := map[string]int{}
			for _, path := range paths {
				counts[path]++
			}
			if calls != wantCalls || len(paths) != len(prefixes)*3 {
				t.Fatalf("providers=%d routes=%v", calls, paths)
			}
			for _, prefix := range prefixes {
				for _, endpoint := range []string{"/v1/sync_data/tabla_info", "/v2/sync_data/tabla_info", "/v1/sync_data/sync"} {
					if counts[prefix+endpoint] != 1 {
						t.Errorf("expected exactly one route %s%s: %v", prefix, endpoint, paths)
					}
				}
			}
		})
	}
}
