package tareo

import "context"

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

func (s *TareoService) GetCultivos(ctx context.Context, sucursal string) ([]Cultivo, error) {
	return list[Cultivo](ctx, s, sucursal, "/v1/cultivos")
}
