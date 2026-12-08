# Resolución dinámica de tablas

`LoadModule(descriptors...)` conserva su API estática. Para resolver descriptores
en cada petición, registrar `LoadConfiguredModule(Config{...})` con un constructor
Fx de una implementación de `usecase.DescriptorResolver`:

```go
type DescriptorResolver interface {
    ResolveTable(context.Context, string) (descriptor.TableDescriptor, error)
}
```

El contexto es el de la petición autenticada. El resolutor pertenece al servicio:
debe autorizar el acceso y construir descriptores de confianza. No debe aceptar
nombres físicos arbitrarios enviados por el cliente. `Table` puede identificar
una tabla cualificada (`empresa.tabla`); `Alias` debe coincidir con el nombre
público solicitado. Los identificadores físicos deben estar validados/citados
por la implementación, ya que se usan para construir SQL.

El SDK arma los handlers internamente. Cada módulo configurado mantiene privados
su resolutor, repositorio y motor; exporta únicamente sus rutas al grupo HTTP.
Fx construye el resolutor e inyecta sus dependencias desde la aplicación.

```go
fx.New(
    fx.Provide(NewRepository, NewPermissions),
    sqlsyncdata.LoadModule(staticTables...),
    sqlsyncdata.LoadConfiguredModule(sqlsyncdata.Config{
        PathPrefix: "/cartillas",
        Resolver: NewCartillasResolver,
    }),
    sqlsyncdata.LoadConfiguredModule(sqlsyncdata.Config{
        PathPrefix: "/otro",
        Resolver: NewOtroResolver,
    }),
)
```

Los constructores pueden devolver un tipo concreto que implemente la interfaz.
No hace falta registrar el constructor otra vez con `fx.Provide`.
`PathPrefix` es opcional y vacío por defecto. Se normalizan las barras iniciales
y finales. Las instancias que coexisten deben usar prefijos distintos.
Por ejemplo, `/cartillas` registra `/cartillas/v1/sync_data/tabla_info`,
`/cartillas/v2/sync_data/tabla_info` y `/cartillas/v1/sync_data/sync`.
El módulo estático mantiene sus rutas originales.

En Dart, la instancia correspondiente se configura con
`TableSyncService(serviceID: "...", pathPrefix: "/cartillas")`.
Omitir `pathPrefix` conserva las rutas actuales. El prefijo selecciona endpoints;
no crea un espacio de nombres de tablas o checkpoints en SQLite. Si dos servicios
usan el mismo nombre local para datos distintos, necesitan bases independientes.

El modo dinámico consulta las columnas sin caché para reflejar cambios de esquema
y evitar reutilizar metadata entre empresas. La introspección admite nombres
cualificados mediante `to_regclass`.

Esto no incorpora las reglas de negocio de un servicio al guardado genérico:
el motor sigue escribiendo mediante su repositorio. Las validaciones específicas
de registros, archivos y relaciones requieren su integración concreta.
