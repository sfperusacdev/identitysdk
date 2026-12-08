package tareo

import (
	"context"

	"github.com/sfperusacdev/identitysdk/xreq"
)

type Labor struct {
	Codigo            string `json:"codigo"`
	Descripcion       string `json:"descripcion"`
	ActividadCodigo   string `json:"actividad_codigo"`
	ReferenciaExterna string `json:"referencia_externa"`
}

type Actividad struct {
	Codigo            string  `json:"codigo"`
	Descripcion       string  `json:"descripcion"`
	ReferenciaExterna string  `json:"referencia_externa"`
	EsRendimiento     bool    `json:"es_rendimiento"`
	Labores           []Labor `json:"labores"`
}

func (s *TareoService) GetActividades(ctx context.Context, empresa, sucursal string) ([]Actividad, error) {
	baseURL, err := s.env.GetTareoServiceURL(ctx, empresa)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []Actividad `json:"data"`
	}
	if err := xreq.MakeRequest(ctx, baseURL, "/v1/integracion/actividades",
		xreq.WithAccessToken(s.env.AccessToken()),
		xreq.WithQueryParam("empresa", empresa),
		xreq.WithQueryParam("sucursal", sucursal),
		xreq.WithUnmarshalResponseInto(&response),
	); err != nil {
		return nil, err
	}
	return response.Data, nil
}
