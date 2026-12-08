package global

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/sfperusacdev/identitysdk/xreq"
)

type ConsumidorTipo struct {
	Codigo      string `json:"codigo"`
	Descripcion string `json:"descripcion"`
}

type LoteConsumidor struct {
	Codigo      string  `json:"codigo"`
	Descripcion *string `json:"descripcion"`
	PadreCodigo *string `json:"padre_codigo"`
}

// SincronizarLotes envía juntos los lotes activos de la sucursal, incluidos sus padres.
func (s *GlobalService) SincronizarLotes(ctx context.Context, lotes []LoteConsumidor) error {
	if len(lotes) == 0 {
		return nil
	}
	empresa, sucursal := s.env.Empresa_Sucursal(ctx)
	apiurl, err := s.env.GetGeneralServiceURL(ctx, empresa)
	if err != nil {
		return err
	}
	return xreq.MakeRequest(ctx, apiurl, "/api/v1/consumidores/sync/lotes",
		xreq.WithMethod(http.MethodPost),
		xreq.WithQueryParam("sucursal", sucursal),
		xreq.WithAuthorization(s.env.SessionToken(ctx)),
		xreq.WithJSONBody(map[string][]LoteConsumidor{"lotes": lotes}),
	)
}

// ConsumidorHistorico contiene los datos de presentación de un consumidor activo o dado de baja.
type ConsumidorHistorico struct {
	Codigo      string `json:"codigo"`
	Descripcion string `json:"descripcion"`
}

// ConsumidoresPorCodigos consulta códigos completos para reportes. Omite los no encontrados
// y devuelve un error sin resultados parciales si falla alguna petición.
func (s *GlobalService) ConsumidoresPorCodigos(ctx context.Context, codigos []string) ([]ConsumidorHistorico, error) {
	if len(codigos) == 0 {
		return []ConsumidorHistorico{}, nil
	}
	empresa, sucursal := s.env.Empresa_Sucursal(ctx)
	apiurl, err := s.env.GetGeneralServiceURL(ctx, empresa)
	if err != nil {
		return nil, err
	}
	unicos := make([]string, 0, len(codigos))
	vistos := make(map[string]struct{}, len(codigos))
	for _, codigo := range codigos {
		if _, ok := vistos[codigo]; !ok {
			unicos = append(unicos, codigo)
			vistos[codigo] = struct{}{}
		}
	}
	resultado := []ConsumidorHistorico{}
	for lote := range slices.Chunk(unicos, 1000) {
		var respuesta struct {
			Data []ConsumidorHistorico `json:"data"`
		}
		if err := xreq.MakeRequest(ctx, apiurl, "/api/v1/consumidores/por-codigos",
			xreq.WithMethod(http.MethodPost),
			xreq.WithQueryParam("sucursal", sucursal),
			xreq.WithAuthorization(s.env.SessionToken(ctx)),
			xreq.WithJSONBody(map[string][]string{"codigos": lote}),
			xreq.WithUnmarshalResponseInto(&respuesta),
		); err != nil {
			return nil, err
		}
		if respuesta.Data == nil {
			return nil, fmt.Errorf("respuesta de consumidores por códigos sin data")
		}
		resultado = append(resultado, respuesta.Data...)
	}
	return resultado, nil
}

type Consumidor struct {
	Codigo            string          `json:"codigo"`
	Descripcion       string          `json:"descripcion"`
	Padre             *string         `json:"padre"`
	Tipo              *ConsumidorTipo `json:"tipo"`
	ReferenciaExterna string          `json:"referencia_externa"`
	Hierarchy         []string        `json:"hierarchy"`
}

func (s *GlobalService) ConsumidoresPorEmpresa(ctx context.Context, empresa string) ([]Consumidor, error) {
	baseURL, err := s.env.GetGeneralServiceURL(ctx, empresa)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []Consumidor `json:"data"`
	}
	if err := xreq.MakeRequest(ctx, baseURL, "/v1/integracion/consumidores",
		xreq.WithAccessToken(s.env.AccessToken()),
		xreq.WithQueryParam("empresa", empresa),
		xreq.WithUnmarshalResponseInto(&response),
	); err != nil {
		return nil, err
	}
	return response.Data, nil
}

func (s *GlobalService) Consumidores(ctx context.Context) ([]Consumidor, error) {
	empresa, sucursal := s.env.Empresa_Sucursal(ctx)
	apiurl, err := s.env.GetGeneralServiceURL(ctx, empresa)
	if err != nil {
		return nil, err
	}

	var apiResponse struct {
		Data []Consumidor `json:"data"`
	}

	if err := xreq.MakeRequest(ctx, apiurl,
		"/api/v1/consumidores",
		xreq.WithQueryParam("sucursal", sucursal),
		xreq.WithUnmarshalResponseInto(&apiResponse),
		xreq.WithAuthorization(s.env.SessionToken(ctx)),
	); err != nil {
		return nil, err
	}
	return apiResponse.Data, nil
}
