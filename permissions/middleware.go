package permissions

import (
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/sfperusacdev/identitysdk"
	"github.com/user0608/goones/answer"
	"github.com/user0608/goones/errs"
)

type PermissionMiddlewareBuilder func(permissions []string) echo.MiddlewareFunc

func NewPermissionMiddlewareBuilder() PermissionMiddlewareBuilder {
	return func(permissions []string) echo.MiddlewareFunc {
		return func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
				ctx := c.Request().Context()
				_, sucursal := identitysdk.Empresa_Sucursal(ctx)

				adminSucursal := identitysdk.HasPermission(ctx, "admin", sucursal)
				adminGlobal := identitysdk.HasPermission(ctx, "admin", "*")

				var missingPermissions []string
				for _, permission := range permissions {
					var allowed bool
					switch {
					case strings.HasPrefix(permission, "*:"):
						id := strings.TrimPrefix(permission, "*:")
						allowed = adminGlobal || identitysdk.HasPermission(ctx, id, "*")
					case strings.HasPrefix(permission, "g:"):
						permission = strings.TrimPrefix(permission, "g:")
						allowed = adminSucursal || identitysdk.HasPerm(ctx, permission)
					default:
						allowed = adminSucursal || identitysdk.HasPermission(ctx, permission, sucursal)
					}
					if !allowed {
						missingPermissions = append(missingPermissions, permission)
					}
				}

				if len(missingPermissions) > 0 {
					message := "No tienes permiso para realizar esta acción. Permisos requeridos: " + strings.Join(missingPermissions, ", ")
					return answer.Err(c, errs.ForbiddenDirect(message))
				}

				return next(c)
			}
		}
	}
}
