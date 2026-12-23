package contratos

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/sfperusacdev/identitysdk/xreq"
)

// PlanillasPorCodigos recibe códigos completos. Omite trabajadores inexistentes
// y devuelve una cadena vacía para quienes no tienen planilla.
func (s *ContratosService) PlanillasPorCodigos(ctx context.Context, codigos []string) (map[string]string, error) {
	result := make(map[string]string, len(codigos))
	if len(codigos) == 0 {
		return result, nil
	}
	url, err := s.env.GetContratosServiceURL(ctx, s.env.Empresa(ctx))
	if err != nil {
		return nil, err
	}
	unicos := make([]string, 0, len(codigos))
	vistos := make(map[string]struct{}, len(codigos))
	for _, codigo := range codigos {
		if _, ok := vistos[codigo]; !ok {
			vistos[codigo] = struct{}{}
			unicos = append(unicos, codigo)
		}
	}
	for lote := range slices.Chunk(unicos, 1000) {
		var respuesta struct {
			Data map[string]string `json:"data"`
		}
		if err := xreq.MakeRequest(ctx, url, "/api/v1/trabajadores/planillas/por-codigos",
			xreq.WithMethod(http.MethodPost),
			xreq.WithAuthorization(s.env.SessionToken(ctx)),
			xreq.WithJSONBody(map[string][]string{"codigos": lote}),
			xreq.WithUnmarshalResponseInto(&respuesta),
		); err != nil {
			return nil, err
		}
		if respuesta.Data == nil {
			return nil, errors.New("respuesta de planillas por códigos sin data")
		}
		maps.Copy(result, respuesta.Data)
	}
	return result, nil
}
