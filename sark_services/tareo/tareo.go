package tareo

import (
	"context"

	bridgeidentity "github.com/sfperusacdev/identitysdk/sark_services/identity"
	"github.com/sfperusacdev/identitysdk/xreq"
)

type TareoService struct {
	env bridgeidentity.IdentityProvider
}

func NewTareoService(env bridgeidentity.IdentityProvider) *TareoService {
	return &TareoService{env: env}
}

func list[T any](ctx context.Context, s *TareoService, sucursal, path string) ([]T, error) {
	baseURL, err := s.env.GetTareoServiceURL(ctx, s.env.Empresa(ctx))
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []T `json:"data"`
	}
	if err := xreq.MakeRequest(ctx, baseURL, path,
		xreq.WithAuthorization(s.env.SessionToken(ctx)),
		xreq.WithQueryParam("sucursal", sucursal),
		xreq.WithUnmarshalResponseInto(&response),
	); err != nil {
		return nil, err
	}
	return response.Data, nil
}
