package tareo

import "context"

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

func (s *TareoService) GetActividades(ctx context.Context, sucursal string) ([]Actividad, error) {
	return list[Actividad](ctx, s, sucursal, "/v1/actividades")
}
