package sqlsyncdata

import (
	"fmt"
	"github.com/sfperusacdev/identitysdk/httpapi"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/descriptor"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/handlers"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/repos"
	"github.com/sfperusacdev/identitysdk/setup/sqlsyncdata/usecase"
	"go.uber.org/fx"
	"strings"
)

func LoadModule(descriptors ...descriptor.TableDescriptor) fx.Option {
	return loadModule(
		fx.Supply(usecase.TableDescriptors(descriptors)),
		fx.Provide(usecase.NewSQLTableUsecase),
	)
}

// Config wires an independent synchronization instance.
type Config struct {
	// PathPrefix is optional; empty preserves the default endpoint paths.
	PathPrefix string
	// Resolver is an Fx constructor returning a DescriptorResolver implementation.
	// Fx injects its dependencies from the application.
	Resolver any
}

type prefixedRoute struct {
	httpapi.Route
	prefix string
}

func (r prefixedRoute) GetPath() string { return r.prefix + r.Route.GetPath() }

// LoadConfiguredModule builds the engine and handlers with module-private dependencies.
// Each concurrently registered instance must use a distinct path prefix.
func LoadConfiguredModule(config Config) fx.Option {
	prefix := strings.Trim(config.PathPrefix, "/")
	if strings.ContainsAny(prefix, "?#:* \t\r\n") || strings.Contains(prefix, "//") {
		return fx.Error(fmt.Errorf("invalid sync path prefix %q", config.PathPrefix))
	}
	if prefix != "" {
		prefix = "/" + prefix
	}
	return fx.Module("sqlsyncdata"+prefix,
		fx.Provide(fx.Annotate(config.Resolver, fx.As(new(usecase.DescriptorResolver))), fx.Private),
		fx.Provide(repos.NewSQLTableRepository, usecase.NewDynamicSQLTableUsecase, fx.Private),
		fx.Provide(fx.Annotate(
			func(lc fx.Lifecycle, engine *usecase.SQLTableUsecase) []httpapi.Route {
				return []httpapi.Route{
					prefixedRoute{handlers.NewGetTableSqlInfoHandler(lc, engine), prefix},
					prefixedRoute{handlers.NewGetTableSqlInfoV2Handler(lc, engine), prefix},
					prefixedRoute{handlers.NewSqlTableSyncDataHandler(lc, engine), prefix},
				}
			},
			fx.ResultTags(`group:"http-routes,flatten"`),
		)),
	)
}

func loadModule(options ...fx.Option) fx.Option {
	return fx.Module("sqlsyncdata",
		fx.Options(options...),
		fx.Provide(repos.NewSQLTableRepository),
		fx.Provide(
			httpapi.AsRoute(handlers.NewGetTableSqlInfoHandler),
			httpapi.AsRoute(handlers.NewGetTableSqlInfoV2Handler),
			httpapi.AsRoute(handlers.NewSqlTableSyncDataHandler),
		),
	)
}
