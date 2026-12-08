package tareo

import (
	"context"

	"github.com/sfperusacdev/identitysdk/xreq"
)

type Variedad struct {
	Codigo            string `json:"codigo"`
	CultivoCodigo     string `json:"cultivo_codigo"`
	Descripcion       string `json:"descripcion"`
	ReferenciaExterna string `json:"referencia_externa"`
}

type Cultivo struct {
	Codigo            string     `json:"codigo"`
	Descripcion       string     `json:"descripcion"`
	ReferenciaExterna string     `json:"referencia_externa"`
	Variedades        []Variedad `json:"variedades"`
}

func (s *TareoService) GetCultivos(ctx context.Context, empresa, sucursal string) ([]Cultivo, error) {
	baseURL, err := s.env.GetTareoServiceURL(ctx, empresa)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []Cultivo `json:"data"`
	}
	if err := xreq.MakeRequest(ctx, baseURL, "/v1/integracion/cultivos",
		xreq.WithAccessToken(s.env.AccessToken()),
		xreq.WithQueryParam("empresa", empresa),
		xreq.WithQueryParam("sucursal", sucursal),
		xreq.WithUnmarshalResponseInto(&response),
	); err != nil {
		return nil, err
	}
	return response.Data, nil
}
