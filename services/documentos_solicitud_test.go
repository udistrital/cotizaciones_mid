package services

import (
	"net/http"
	"testing"
)

func TestRespuestaGestorParcial(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   any
		want   bool
	}{
		{
			name:   "http partial content",
			status: http.StatusPartialContent,
			body:   map[string]any{"UID": "document-uid"},
			want:   true,
		},
		{
			name:   "partial code as string",
			status: http.StatusOK,
			body:   map[string]any{"Code": "206"},
			want:   true,
		},
		{
			name:   "partial code as number",
			status: http.StatusOK,
			body:   map[string]any{"code": float64(http.StatusPartialContent)},
			want:   true,
		},
		{
			name:   "partial status text",
			status: http.StatusOK,
			body:   map[string]any{"Status": "partially successful"},
			want:   true,
		},
		{
			name:   "partial status nested in gestor envelope",
			status: http.StatusOK,
			body: map[string]any{
				"res": map[string]any{"Status": "206"},
			},
			want: true,
		},
		{
			name:   "complete response",
			status: http.StatusOK,
			body:   map[string]any{"Status": "200", "UID": "document-uid"},
			want:   false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := respuestaGestorParcial(test.status, test.body); got != test.want {
				t.Fatalf("respuestaGestorParcial() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestBuscarUIDEnRespuestaAceptaBodyDelAdaptadorDocumental(t *testing.T) {
	body := map[string]any{
		"Body": []any{
			map[string]any{"Id": float64(17), "Enlace": "document-uid"},
		},
	}

	if got := buscarUIDEnRespuesta(body); got != "document-uid" {
		t.Fatalf("buscarUIDEnRespuesta() = %q, want %q", got, "document-uid")
	}
}
