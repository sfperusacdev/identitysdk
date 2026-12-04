package global

import (
	"context"
	"errors"
	"time"

	"github.com/sfperusacdev/identitysdk/xreq"
)

type ConsumidorReplica struct {
	Codigo            string     `json:"codigo"`
	Descripcion       *string    `json:"descripcion"`
	ReferenciaExterna *string    `json:"referencia_externa"`
	Tipo              *string    `json:"tipo"`
	PadreCodigo       *string    `json:"padre_codigo"`
	CreatedAt         *time.Time `json:"created_at"`
	CreatedBy         *string    `json:"created_by"`
	UpdatedAt         *time.Time `json:"updated_at"`
	UpdatedBy         *string    `json:"updated_by"`
	DeletedAt         *time.Time `json:"deleted_at"`
}

// ConsumidoresParaReplica obtiene todos los consumidores de la empresa, incluidas las bajas.
func (s *GlobalService) ConsumidoresParaReplica(ctx context.Context) ([]ConsumidorReplica, error) {
	apiurl, err := s.env.GetGeneralServiceURL(ctx, s.env.Empresa(ctx))
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []ConsumidorReplica `json:"data"`
	}
	if err := xreq.MakeRequest(ctx, apiurl, "/api/v1/consumidores/replica",
		xreq.WithAuthorization(s.env.SessionToken(ctx)),
		xreq.WithUnmarshalResponseInto(&response),
	); err != nil {
		return nil, err
	}
	if response.Data == nil {
		return nil, errors.New("respuesta de réplica de consumidores sin data")
	}
	return response.Data, nil
}
