package tareo

import (
	"context"

	"github.com/sfperusacdev/identitysdk/xreq"
)

type LoteNivel struct {
	Codigo      string `json:"codigo"`
	Descripcion string `json:"descripcion"`
	Orden       int    `json:"orden"`
}

type LoteConsumidor struct {
	Codigo      string `json:"codigo"`
	Descripcion string `json:"descripcion"`
}

type Lote struct {
	Codigo        string          `json:"codigo"`
	Descripcion   string          `json:"descripcion"`
	Padre         *string         `json:"padre"`
	Nivel         *LoteNivel      `json:"nivel"`
	Hierarchy     []string        `json:"hierarchy"`
	RefConsumidor *LoteConsumidor `json:"consumidor"`
}

func (s *TareoService) GetLotes(ctx context.Context, empresa, sucursal string) ([]Lote, error) {
	baseURL, err := s.env.GetTareoServiceURL(ctx, empresa)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []Lote `json:"data"`
	}
	if err := xreq.MakeRequest(ctx, baseURL, "/v1/integracion/lotes",
		xreq.WithAccessToken(s.env.AccessToken()),
		xreq.WithQueryParam("empresa", empresa),
		xreq.WithQueryParam("sucursal", sucursal),
		xreq.WithUnmarshalResponseInto(&response),
	); err != nil {
		return nil, err
	}
	return response.Data, nil
}
