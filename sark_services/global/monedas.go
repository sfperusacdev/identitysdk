package global

import (
	"context"
	"net/url"
	"strings"

	"github.com/sfperusacdev/identitysdk/xreq"
	"github.com/user0608/goones/errs"
)

type Moneda struct {
	Codigo            string `json:"codigo"`
	Nombre            string `json:"nombre"`
	Simbolo           string `json:"simbolo"`
	Decimales         int    `json:"decimales"`
	Activo            bool   `json:"activo"`
	ReferenciaExterna string `json:"referencia_externa"`
}

func (s *GlobalService) ObtenerMoneda(ctx context.Context, codigo string) (*Moneda, error) {
	empresa := s.env.Empresa(ctx)
	if empresa == "" || strings.Contains(empresa, "#") {
		return nil, errs.BadRequestDirect("Empresa no disponible en el contexto")
	}
	if strings.Contains(codigo, ".") && !strings.HasPrefix(codigo, empresa+".") {
		return nil, errs.BadRequestDirect("La moneda no pertenece a la empresa actual")
	}
	apiURL, err := s.env.GetGeneralServiceURL(ctx, empresa)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data *Moneda `json:"data"`
	}
	if err := xreq.MakeRequest(ctx, apiURL, "/api/v1/monedas/"+url.PathEscape(codigo), xreq.WithAuthorization(s.env.SessionToken(ctx)), xreq.WithUnmarshalResponseInto(&response)); err != nil {
		return nil, err
	}
	if response.Data == nil {
		return nil, errs.InternalErrorDirect("La respuesta de monedas no contiene data")
	}
	return response.Data, nil
}
