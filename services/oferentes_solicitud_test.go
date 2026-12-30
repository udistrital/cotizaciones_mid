package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	beego "github.com/beego/beego/v2/server/web"

	"github.com/udistrital/cotizaciones_mid/models"
)

type crudOferentesSolicitudFalso struct {
	cuerpo                string
	query                 string
	status                int
	maestroCuerpo         string
	maestroStatus         int
	consultasAsociaciones int
}

func (f *crudOferentesSolicitudFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if strings.HasPrefix(r.URL.Path, "/v1/mst_solicitud_cotizacion/") {
		status := f.maestroStatus
		if status == 0 {
			status = http.StatusOK
		}
		cuerpo := f.maestroCuerpo
		if cuerpo == "" {
			id := strings.TrimPrefix(r.URL.Path, "/v1/mst_solicitud_cotizacion/")
			cuerpo = fmt.Sprintf(`{"Data":{"Id":%s,"Activo":true}}`, id)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, cuerpo)
		return
	}
	f.query = r.URL.Query().Get("query")
	f.consultasAsociaciones++
	w.WriteHeader(f.status)
	_, _ = io.WriteString(w, f.cuerpo)
}

func nuevoCRUDOferentesSolicitudFalso(t *testing.T, falso *crudOferentesSolicitudFalso) {
	t.Helper()
	servidor := httptest.NewServer(falso)
	t.Cleanup(servidor.Close)

	configurarHostCRUDOferentesSolicitud(t, claveHostCotizaciones, servidor.URL)
}

func configurarHostCRUDOferentesSolicitud(t *testing.T, clave, host string) {
	t.Helper()
	anterior, _ := beego.AppConfig.String(clave)
	if err := beego.AppConfig.Set(clave, host+"/v1"); err != nil {
		t.Fatalf("no se pudo configurar el host del CRUD: %v", err)
	}
	t.Cleanup(func() { _ = beego.AppConfig.Set(clave, anterior) })
}

func nuevoCRUDIdentidadFalso(t *testing.T, clave string, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	servidor := httptest.NewServer(handler)
	t.Cleanup(servidor.Close)
	configurarHostCRUDOferentesSolicitud(t, clave, servidor.URL)
	return servidor
}

func respuestaCRUDLista[T any](t *testing.T, registros []T) string {
	return respuestaCRUDListaConTotal(t, registros, len(registros))
}

func respuestaCRUDListaConTotal[T any](t *testing.T, registros []T, total int) string {
	t.Helper()
	cuerpo, err := json.Marshal(struct {
		Data  []T `json:"Data"`
		Total int `json:"Total"`
	}{Data: registros, Total: total})
	if err != nil {
		t.Fatalf("no se pudo serializar respuesta falsa: %v", err)
	}
	return string(cuerpo)
}

func identidadPorProveedor(t *testing.T, resultado models.OferentesSolicitudData, proveedorID int) models.IdentidadProveedor {
	t.Helper()
	for _, identidad := range resultado.IdentidadProveedores {
		if identidad.ProveedorId == proveedorID {
			return identidad
		}
	}
	t.Fatalf("no se encontró identidad para proveedor %d: %+v", proveedorID, resultado.IdentidadProveedores)
	return models.IdentidadProveedor{}
}

type resolverParametroOferentesFalso struct {
	id        int
	error     error
	consultas *[]string
}

func (r resolverParametroOferentesFalso) ResolverPorCodigo(_ context.Context, tipo, codigo string) (int, error) {
	if r.consultas != nil {
		*r.consultas = append(*r.consultas, tipo+"|"+codigo)
	}
	if r.error != nil {
		return 0, r.error
	}
	if tipo != tipoParametroCanalContacto || codigo != "EMAIL" {
		return 0, errParametroNoEncontrado
	}
	return r.id, nil
}

func nuevoServicioOferentesSolicitud() *OferentesSolicitudService {
	return NewOferentesSolicitudService(resolverParametroOferentesFalso{id: 91})
}

func infoComplementariaOferente(
	t *testing.T,
	id, terceroID int,
	codigo, grupo string,
	dato any,
) infoComplementariaTerceroCRUD {
	t.Helper()
	raw, err := json.Marshal(dato)
	if err != nil {
		t.Fatalf("no se pudo serializar el dato de dirección: %v", err)
	}
	return infoComplementariaTerceroCRUD{
		Id:        id,
		TerceroId: &referenciaIdentidadCRUD{Id: terceroID},
		InfoComplementariaId: &catalogoInfoComplementariaCRUD{
			CodigoAbreviacion: codigo,
			GrupoInfoComplementariaId: &grupoInfoComplementariaCRUD{
				CodigoAbreviacion: grupo,
			},
		},
		Dato:   raw,
		Activo: true,
	}
}

func contactoOferente(id, proveedorID, canalID int, valor any) contactoProveedorCRUD {
	valorJSON, err := json.Marshal(valor)
	if err != nil {
		panic(err)
	}
	return contactoProveedorCRUD{
		Id:                  id,
		ProveedorId:         &referenciaIdentidadCRUD{Id: proveedorID},
		TipoCanalContactoId: canalID,
		Proposito:           "NOTIFICACIONES",
		ValorEspecifico:     valorJSON,
		Activo:              true,
	}
}

func TestListarOferentesSolicitudConsultaRaizYDevuelveProveedoresUnicos(t *testing.T) {
	falso := &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":12,"Activo":true},` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":7,"Activo":true},` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":12,"Activo":true}` +
			`],"Total":3}`,
	}
	nuevoCRUDOferentesSolicitudFalso(t, falso)
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
	})

	resultado, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
	if err != nil {
		t.Fatalf("Listar() error = %v", err)
	}
	if falso.query != "MstSolicitudCotizacionId.Id:42,Activo:true" {
		t.Fatalf("filtro CRUD = %q", falso.query)
	}
	if resultado.SolicitudId != 42 || len(resultado.Proveedores) != 2 ||
		resultado.Proveedores[0] != 7 || resultado.Proveedores[1] != 12 {
		t.Fatalf("resultado = %+v", resultado)
	}
	if len(resultado.IdentidadProveedores) != 2 {
		t.Fatalf("identidades no alineadas con oferentes = %+v", resultado.IdentidadProveedores)
	}
}

func TestListarOferentesSolicitudPreservaListaVacia(t *testing.T) {
	falso := &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[],"Total":0}`,
	}
	nuevoCRUDOferentesSolicitudFalso(t, falso)

	resultado, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
	if err != nil {
		t.Fatalf("Listar() error = %v", err)
	}
	if falso.consultasAsociaciones != 1 {
		t.Fatalf("consultas de asociaciones = %d, se esperaba una", falso.consultasAsociaciones)
	}
	if resultado.SolicitudId != 42 || resultado.Proveedores == nil ||
		len(resultado.Proveedores) != 0 {
		t.Fatalf("resultado vacío = %+v", resultado)
	}
	if resultado.IdentidadProveedores == nil || len(resultado.IdentidadProveedores) != 0 {
		t.Fatalf("identidades para lista vacía = %+v", resultado.IdentidadProveedores)
	}
}

func TestListarOferentesSolicitudRechazaMaestroInexistenteOInactivo(t *testing.T) {
	for _, prueba := range []struct {
		nombre        string
		maestroStatus int
		maestroCuerpo string
	}{
		{
			nombre:        "inexistente",
			maestroStatus: http.StatusNotFound,
			maestroCuerpo: `{"Success":false}`,
		},
		{
			nombre:        "inactivo",
			maestroStatus: http.StatusOK,
			maestroCuerpo: `{"Data":{"Id":42,"Activo":false}}`,
		},
	} {
		t.Run(prueba.nombre, func(t *testing.T) {
			falso := &crudOferentesSolicitudFalso{
				status:        http.StatusOK,
				cuerpo:        `{"Success":true,"Status":"200","Data":[],"Total":0}`,
				maestroStatus: prueba.maestroStatus,
				maestroCuerpo: prueba.maestroCuerpo,
			}
			nuevoCRUDOferentesSolicitudFalso(t, falso)

			_, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
			var solicitudErr *SolicitudError
			if !errors.As(err, &solicitudErr) ||
				solicitudErr.StatusCode != http.StatusNotFound ||
				solicitudErr.Message != msgSolicitudNoExiste {
				t.Fatalf("error = %v, se esperaba 404 por solicitud no encontrada", err)
			}
			if falso.consultasAsociaciones != 0 {
				t.Fatalf("se consultaron asociaciones antes de validar el maestro: %d", falso.consultasAsociaciones)
			}
		})
	}
}

func TestListarOferentesSolicitudErrorAlValidarMaestroEsBadGateway(t *testing.T) {
	falso := &crudOferentesSolicitudFalso{
		maestroStatus: http.StatusServiceUnavailable,
		maestroCuerpo: `{"Success":false}`,
	}
	nuevoCRUDOferentesSolicitudFalso(t, falso)

	_, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
	var solicitudErr *SolicitudError
	if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("error = %v, se esperaba 502 por error de dependencia", err)
	}
	if falso.consultasAsociaciones != 0 {
		t.Fatalf("se consultaron asociaciones tras fallar la validación: %d", falso.consultasAsociaciones)
	}
}

func TestListarOferentesSolicitudRechazaAsociacionDeOtraSolicitud(t *testing.T) {
	nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: `{"Success":true,"Status":"200","Data":[` +
			`{"MstSolicitudCotizacionId":{"Id":99},"ProveedorId":12,"Activo":true}` +
			`],"Total":1}`,
	})

	_, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
	if err == nil || !strings.Contains(err.Error(), msgConsultarOferentesSolicitud) {
		t.Fatalf("error = %v, se esperaba rechazo por correspondencia", err)
	}
}

func TestListarOferentesSolicitudRechazaIdRaizInvalido(t *testing.T) {
	_, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 0)
	if err == nil || !strings.Contains(err.Error(), msgSolicitudIDOferentesInvalido) {
		t.Fatalf("error = %v, se esperaba identificador inválido", err)
	}
}

func TestListarOferentesSolicitudEnriqueceIdentidadPorIDConConsultasAgrupadas(t *testing.T) {
	nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: `{"Data":[` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":15,"Activo":true},` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":7,"Activo":true},` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":20,"Activo":true},` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":12,"Activo":true}` +
			`],"Total":4}`,
	})

	var consultasProveedor, consultasTercero, consultasIdentificacion []string
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/proveedor/":
			consultasProveedor = append(consultasProveedor, r.URL.Query().Get("query"))
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []proveedorIdentidadCRUD{
				{Id: 20, TerceroId: intRef(200)},
				{Id: 7, TerceroId: intRef(70)},
				{Id: 15},
				{Id: 12, TerceroId: intRef(120)},
			}))
		case "/v1/proveedor_natural/":
			consultasProveedor = append(consultasProveedor, r.URL.Query().Get("query"))
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []perfilProveedorCRUD{{Id: 15}, {Id: 7}}))
		case "/v1/proveedor_juridico/":
			consultasProveedor = append(consultasProveedor, r.URL.Query().Get("query"))
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []perfilProveedorCRUD{{Id: 15}, {Id: 12}}))
		case "/v1/contacto/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []contactoProveedorCRUD{}))
		default:
			http.NotFound(w, r)
		}
	})
	nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tercero/":
			consultasTercero = append(consultasTercero, r.URL.Query().Get("query"))
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []terceroIdentidadCRUD{
				{Id: 120, NombreCompleto: "Empresa Doce"},
				{Id: 70, NombreCompleto: "Persona Siete"},
			}))
		case "/v1/datos_identificacion/":
			consultasIdentificacion = append(consultasIdentificacion, r.URL.Query().Get("query"))
			registros := []identificacionProveedorCRUD{{
				Id:                 700,
				TerceroId:          &referenciaIdentidadCRUD{Id: 70},
				TipoDocumentoId:    &tipoDocumentoIdentidadCRUD{CodigoAbreviacion: "NIT"},
				Numero:             "900700",
				DigitoVerificacion: floatRef(7),
				Activo:             true,
			}}
			_, _ = io.WriteString(w, respuestaCRUDLista(t, registros))
		case "/v1/info_complementaria_tercero/":
			_, _ = io.WriteString(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	})

	resultado, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
	if err != nil {
		t.Fatalf("Listar() error = %v", err)
	}
	if len(resultado.Proveedores) != 4 || resultado.Proveedores[0] != 7 ||
		resultado.Proveedores[1] != 12 || resultado.Proveedores[2] != 15 ||
		resultado.Proveedores[3] != 20 {
		t.Fatalf("Proveedores dejó de ser la lista numérica ordenada: %+v", resultado.Proveedores)
	}
	jsonRespuesta, err := json.Marshal(resultado)
	if err != nil {
		t.Fatalf("no se pudo serializar la respuesta: %v", err)
	}
	var respuestaCompatible struct {
		Proveedores []int `json:"Proveedores"`
	}
	if err := json.Unmarshal(jsonRespuesta, &respuestaCompatible); err != nil {
		t.Fatalf("Proveedores debe serializarse como arreglo numérico: %v", err)
	}
	if len(respuestaCompatible.Proveedores) != 4 ||
		respuestaCompatible.Proveedores[0] != 7 ||
		respuestaCompatible.Proveedores[1] != 12 ||
		respuestaCompatible.Proveedores[2] != 15 ||
		respuestaCompatible.Proveedores[3] != 20 {
		t.Fatalf("Proveedores serializado = %+v", respuestaCompatible.Proveedores)
	}
	if len(resultado.IdentidadProveedores) != 4 {
		t.Fatalf("cantidad de identidades = %d, esperada 4", len(resultado.IdentidadProveedores))
	}
	if len(consultasProveedor) != 3 {
		t.Fatalf("consultas agrupadas a Proveedores = %v", consultasProveedor)
	}
	for _, query := range consultasProveedor {
		if query != "Id__in:7|12|15|20" {
			t.Errorf("filtro agrupado a Proveedores = %q", query)
		}
	}
	if len(consultasTercero) != 1 || consultasTercero[0] != "Id__in:70|120|200" {
		t.Fatalf("filtro agrupado a Terceros = %v", consultasTercero)
	}
	if len(consultasIdentificacion) != 1 ||
		consultasIdentificacion[0] != "TerceroId.Id__in:70|120|200,Activo:true,TipoDocumentoId.CodigoAbreviacion:NIT" {
		t.Fatalf("filtro de identificaciones = %v", consultasIdentificacion)
	}

	persona := identidadPorProveedor(t, resultado, 7)
	if persona.TipoPersona.Estado != models.EstadoDatoDisponible || persona.TipoPersona.Valor == nil ||
		*persona.TipoPersona.Valor != "natural" || persona.NombreCompleto.Valor == nil ||
		*persona.NombreCompleto.Valor != "Persona Siete" || persona.Documento.Estado != models.EstadoDatoDisponible ||
		persona.Documento.Numero == nil || *persona.Documento.Numero != "900700" ||
		persona.Documento.DigitoVerificacion == nil || *persona.Documento.DigitoVerificacion != 7 {
		t.Errorf("identidad natural no resuelta: %+v", persona)
	}

	juridica := identidadPorProveedor(t, resultado, 12)
	if juridica.TipoPersona.Estado != models.EstadoDatoDisponible || juridica.TipoPersona.Valor == nil ||
		*juridica.TipoPersona.Valor != "juridica" || juridica.NombreCompleto.Valor == nil ||
		*juridica.NombreCompleto.Valor != "Empresa Doce" ||
		juridica.Documento.Estado != models.EstadoDatoNoDisponible {
		t.Errorf("identidad jurídica sin NIT activo no resuelta correctamente: %+v", juridica)
	}

	ambigua := identidadPorProveedor(t, resultado, 15)
	if ambigua.TipoPersona.Estado != models.EstadoDatoAmbiguo ||
		ambigua.NombreCompleto.Estado != models.EstadoDatoNoDisponible ||
		ambigua.Documento.Estado != models.EstadoDatoNoDisponible {
		t.Errorf("proveedor ambiguo o sin tercero no conservado correctamente: %+v", ambigua)
	}

	sinPerfil := identidadPorProveedor(t, resultado, 20)
	if sinPerfil.TipoPersona.Estado != models.EstadoDatoNoDisponible ||
		sinPerfil.NombreCompleto.Estado != models.EstadoDatoNoDisponible ||
		sinPerfil.Documento.Estado != models.EstadoDatoNoDisponible {
		t.Errorf("proveedor sin perfil o tercero resoluble no conservado: %+v", sinPerfil)
	}
}

func TestListarOferentesSolicitudEnriqueceDireccionYCorreoPorIdentificadores(t *testing.T) {
	nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: `{"Data":[` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":30,"Activo":true},` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":10,"Activo":true},` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":20,"Activo":true}` +
			`],"Total":3}`,
	})

	var consultaContactos string
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/proveedor/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []proveedorIdentidadCRUD{
				{Id: 30, TerceroId: intRef(300)},
				{Id: 20},
				{Id: 10, TerceroId: intRef(100)},
			}))
		case "/v1/proveedor_natural/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []perfilProveedorCRUD{{Id: 10}, {Id: 20}}))
		case "/v1/proveedor_juridico/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []perfilProveedorCRUD{{Id: 30}}))
		case "/v1/contacto/":
			consultaContactos = r.URL.Query().Get("query")
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []contactoProveedorCRUD{
				contactoOferente(32, 30, 91, "legal-duplicado@example.org"),
				contactoOferente(11, 10, 91, "persona@example.org"),
				contactoOferente(31, 30, 91, "legal@example.org"),
			}))
		default:
			http.NotFound(w, r)
		}
	})

	var consultaTerceros, consultaDireccion string
	nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tercero/":
			consultaTerceros = r.URL.Query().Get("query")
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []terceroIdentidadCRUD{
				{Id: 300, NombreCompleto: "Empresa"},
				{Id: 100, NombreCompleto: "Persona"},
			}))
		case "/v1/datos_identificacion/":
			_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
		case "/v1/info_complementaria_tercero/":
			consultaDireccion = r.URL.Query().Get("query")
			registros := []infoComplementariaTerceroCRUD{
				infoComplementariaOferente(t, 3, 300, "DIRECCIÓN", "Grupo_10",
					map[string]any{"Direccion": "Carrera 3 # 4-5", "CiudadId": 18}),
				infoComplementariaOferente(t, 1, 100, "DIRECCIÓN", "Grupo_10",
					map[string]any{"Direccion": "Calle 1 # 2-3", "CiudadId": 8}),
				infoComplementariaOferente(t, 2, 300, "DIRECCIÓN", "Grupo_10",
					map[string]any{"Direccion": "Avenida 7 # 8-9", "CiudadId": 19}),
				infoComplementariaOferente(t, 4, 100, "OTRO_DATO", "Grupo_10",
					map[string]any{"Dato": "ignorar"}),
			}
			_, _ = io.WriteString(w, respuestaCRUDLista(t, registros))
		default:
			http.NotFound(w, r)
		}
	})

	consultasParametro := []string{}
	servicio := NewOferentesSolicitudService(resolverParametroOferentesFalso{
		id: 91, consultas: &consultasParametro,
	})
	resultado, err := servicio.Listar(context.Background(), 42)
	if err != nil {
		t.Fatalf("Listar() error = %v", err)
	}
	if consultaTerceros != "Id__in:100|300" {
		t.Fatalf("consulta agrupada de terceros = %q", consultaTerceros)
	}
	if consultaDireccion != "TerceroId.Id__in:100|300,Activo:true" {
		t.Fatalf("filtro agrupado de direcciones = %q", consultaDireccion)
	}
	if consultaContactos != "ProveedorId.Id__in:10|20|30,Activo:true,TipoCanalContactoId:91,Proposito:NOTIFICACIONES" {
		t.Fatalf("filtro agrupado de contactos = %q", consultaContactos)
	}
	if len(consultasParametro) != 1 || consultasParametro[0] != "MED_COMUNICACION|EMAIL" {
		t.Fatalf("resolución del canal de email = %v", consultasParametro)
	}

	persona := identidadPorProveedor(t, resultado, 10)
	if persona.DireccionRegistrada.Estado != models.EstadoDatoDisponible ||
		persona.CorreoNotificaciones.Estado != models.EstadoDatoDisponible ||
		persona.CorreoNotificaciones.Valor == nil ||
		*persona.CorreoNotificaciones.Valor != "persona@example.org" {
		t.Fatalf("datos disponibles de persona natural = %+v", persona)
	}
	var datoDireccion map[string]any
	if err := json.Unmarshal(persona.DireccionRegistrada.Valor, &datoDireccion); err != nil {
		t.Fatalf("la dirección debe conservar su estructura: %v", err)
	}
	if datoDireccion["Direccion"] != "Calle 1 # 2-3" || datoDireccion["CiudadId"] != float64(8) {
		t.Fatalf("dato estructurado de dirección = %#v", datoDireccion)
	}

	empresa := identidadPorProveedor(t, resultado, 30)
	if empresa.DireccionRegistrada.Estado != models.EstadoDatoAmbiguo ||
		string(empresa.DireccionRegistrada.Valor) != "null" ||
		empresa.CorreoNotificaciones.Estado != models.EstadoDatoAmbiguo ||
		empresa.CorreoNotificaciones.Valor != nil {
		t.Fatalf("datos duplicados deben quedar ambiguos sin elegir uno: %+v", empresa)
	}
	sinTercero := identidadPorProveedor(t, resultado, 20)
	if sinTercero.DireccionRegistrada.Estado != models.EstadoDatoNoDisponible ||
		sinTercero.CorreoNotificaciones.Estado != models.EstadoDatoNoDisponible {
		t.Fatalf("los datos ausentes no deben eliminar al proveedor: %+v", sinTercero)
	}
}

func TestConsultarDireccionesClasificaYDeduplicaValoresNormalizados(t *testing.T) {
	registros := []infoComplementariaTerceroCRUD{
		infoComplementariaOferente(t, 1, 100, "DIRECCIÓN", "Grupo_10",
			json.RawMessage(`{"Direccion":" Calle 1 ","CiudadId":8,"Detalle":{"b":2,"a":1}}`)),
		infoComplementariaOferente(t, 2, 101, "DIRECCIÓN", "Grupo_10",
			json.RawMessage(`{"Direccion":" Calle 2 ","CiudadId":9}`)),
		infoComplementariaOferente(t, 3, 101, "DIRECCIÓN", "Grupo_10",
			json.RawMessage(`{"CiudadId":9,"Direccion":"Calle 2"}`)),
		infoComplementariaOferente(t, 4, 102, "DIRECCIÓN", "Grupo_10",
			map[string]any{"Direccion": "Calle 3"}),
		infoComplementariaOferente(t, 5, 102, "DIRECCIÓN", "Grupo_10",
			map[string]any{"Direccion": "Calle 4"}),
		infoComplementariaOferente(t, 6, 103, "DIRECCIÓN", "Grupo_10", nil),
		infoComplementariaOferente(t, 7, 103, "DIRECCIÓN", "Grupo_10",
			map[string]any{"Direccion": "  "}),
		infoComplementariaOferente(t, 8, 104, "DIRECCIÓN", "Grupo_10",
			map[string]any{"Direccion": "Calle 5", "CiudadId": 10}),
		infoComplementariaOferente(t, 9, 104, "DIRECCIÓN", "Grupo_10",
			json.RawMessage(`null`)),
		infoComplementariaOferente(t, 10, 105, "DIRECCIÓN", "Grupo_10",
			json.RawMessage(`"no es un objeto"`)),
		infoComplementariaOferente(t, 11, 105, "DIRECCIÓN", "Grupo_10", nil),
	}
	nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/v1/info_complementaria_tercero/" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, respuestaCRUDLista(t, registros))
	})

	resultado, err := nuevoServicioOferentesSolicitud().consultarDirecciones(
		context.Background(),
		[]int{100, 101, 102, 103, 104, 105, 106},
	)
	if err != nil {
		t.Fatalf("los datos individuales inválidos no deben interrumpir la consulta: %v", err)
	}
	esperados := map[int]models.EstadoDatoIdentidad{
		100: models.EstadoDatoDisponible,
		101: models.EstadoDatoDisponible,
		102: models.EstadoDatoAmbiguo,
		103: models.EstadoDatoNoDisponible,
		104: models.EstadoDatoAmbiguo,
		105: models.EstadoDatoNoDisponible,
		106: models.EstadoDatoNoDisponible,
	}
	for terceroID, estado := range esperados {
		direccion := resultado[terceroID]
		if direccion.Estado != estado {
			t.Errorf("tercero %d: estado=%q, esperado=%q", terceroID, direccion.Estado, estado)
		}
		if estado != models.EstadoDatoDisponible && string(direccion.Valor) != "null" {
			t.Errorf("tercero %d: el valor no disponible debe ser null, recibido %s",
				terceroID, direccion.Valor)
		}
	}
	for _, terceroID := range []int{100, 101} {
		var dato map[string]any
		if err := json.Unmarshal(resultado[terceroID].Valor, &dato); err != nil {
			t.Fatalf("tercero %d: dirección normalizada inválida: %v", terceroID, err)
		}
		if dato["CiudadId"] == nil {
			t.Errorf("tercero %d: se perdió un campo adicional: %#v", terceroID, dato)
		}
	}
	if got := resultado[100].Valor; string(got) != `{"CiudadId":8,"Detalle":{"a":1,"b":2},"Direccion":"Calle 1"}` {
		t.Errorf("la dirección no quedó canónica ni recortada: %s", got)
	}
}

func TestNormalizarDatoDireccionRechazaRepresentacionesNoUtilizables(t *testing.T) {
	casos := []struct {
		nombre string
		dato   json.RawMessage
	}{
		{nombre: "ausente"},
		{nombre: "vacío", dato: json.RawMessage(`""`)},
		{nombre: "JSON mal formado", dato: json.RawMessage(`{`)},
		{nombre: "null", dato: json.RawMessage(`null`)},
		{nombre: "arreglo", dato: json.RawMessage(`[]`)},
		{nombre: "sin campo Direccion", dato: json.RawMessage(`{"CiudadId":8}`)},
		{nombre: "dirección vacía", dato: json.RawMessage(`{"Direccion":"  "}`)},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			if _, err := normalizarDatoDireccion(caso.dato); err == nil {
				t.Fatal("se esperaba clasificar el dato de dirección como inválido")
			}
		})
	}
}

func TestNormalizarCorreoNotificacionesExigeAddrSpecIndividual(t *testing.T) {
	casos := []struct {
		nombre   string
		valor    json.RawMessage
		esperado string
		valido   bool
	}{
		{nombre: "dirección individual", valor: json.RawMessage(`"persona@example.org"`), esperado: "persona@example.org", valido: true},
		{nombre: "recorta espacios exteriores", valor: json.RawMessage(`"  persona@example.org  "`), esperado: "persona@example.org", valido: true},
		{nombre: "vacío", valor: json.RawMessage(`""`), valido: false},
		{nombre: "solo espacios", valor: json.RawMessage(`" \t "`), valido: false},
		{nombre: "sintaxis inválida", valor: json.RawMessage(`"no es un correo"`), valido: false},
		{nombre: "lista", valor: json.RawMessage(`"uno@example.org, dos@example.org"`), valido: false},
		{nombre: "nombre visible", valor: json.RawMessage(`"Persona <persona@example.org>"`), valido: false},
		{nombre: "comentario", valor: json.RawMessage(`"persona@example.org (personal)"`), valido: false},
		{nombre: "número", valor: json.RawMessage(`42`), valido: false},
		{nombre: "booleano", valor: json.RawMessage(`true`), valido: false},
		{nombre: "objeto", valor: json.RawMessage(`{"correo":"persona@example.org"}`), valido: false},
		{nombre: "arreglo", valor: json.RawMessage(`["persona@example.org"]`), valido: false},
		{nombre: "null", valor: json.RawMessage(`null`), valido: false},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			got, valido := normalizarCorreoNotificaciones(caso.valor)
			if valido != caso.valido || got != caso.esperado {
				t.Fatalf("normalizarCorreoNotificaciones(%s) = (%q, %t), esperado (%q, %t)",
					caso.valor, got, valido, caso.esperado, caso.valido)
			}
		})
	}
}

func TestConsultarCorreosClasificaYDeduplicaValoresNormalizados(t *testing.T) {
	contactos := []contactoProveedorCRUD{
		contactoOferente(1, 1, 91, "uno@example.org"),
		contactoOferente(2, 2, 91, " repetido@example.org "),
		contactoOferente(3, 2, 91, "repetido@example.org"),
		contactoOferente(4, 3, 91, "uno@example.org"),
		contactoOferente(5, 3, 91, "otro@example.org"),
		contactoOferente(6, 4, 91, ""),
		contactoOferente(7, 4, 91, "no es un correo"),
		contactoOferente(8, 5, 91, "valido@example.org"),
		contactoOferente(9, 5, 91, "valor inválido"),
		contactoOferente(10, 6, 91, "Persona <persona@example.org>"),
		contactoOferente(11, 6, 91, "uno@example.org, dos@example.org"),
		contactoOferente(12, 7, 91, 42),
		contactoOferente(13, 8, 91, map[string]any{"correo": "objeto@example.org"}),
		contactoOferente(14, 9, 91, []string{"arreglo@example.org"}),
		contactoOferente(15, 10, 91, nil),
		contactoOferente(16, 11, 91, "valido@example.org"),
		contactoOferente(17, 11, 91, 42),
	}
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/v1/contacto/" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, respuestaCRUDLista(t, contactos))
	})

	resultado, err := nuevoServicioOferentesSolicitud().consultarCorreosNotificaciones(
		context.Background(),
		[]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
	)
	if err != nil {
		t.Fatalf("los correos individuales inválidos no deben interrumpir la consulta: %v", err)
	}
	esperados := map[int]models.EstadoDatoIdentidad{
		1:  models.EstadoDatoDisponible,
		2:  models.EstadoDatoDisponible,
		3:  models.EstadoDatoAmbiguo,
		4:  models.EstadoDatoNoDisponible,
		5:  models.EstadoDatoAmbiguo,
		6:  models.EstadoDatoNoDisponible,
		7:  models.EstadoDatoNoDisponible,
		8:  models.EstadoDatoNoDisponible,
		9:  models.EstadoDatoNoDisponible,
		10: models.EstadoDatoNoDisponible,
		11: models.EstadoDatoAmbiguo,
		12: models.EstadoDatoNoDisponible,
	}
	for proveedorID, estado := range esperados {
		correo := resultado[proveedorID]
		if correo.Estado != estado {
			t.Errorf("proveedor %d: estado=%q, esperado=%q", proveedorID, correo.Estado, estado)
		}
		if estado != models.EstadoDatoDisponible && correo.Valor != nil {
			t.Errorf("proveedor %d: se esperaba Valor null, recibido %q", proveedorID, *correo.Valor)
		}
	}
	for proveedorID, valor := range map[int]string{
		1: "uno@example.org",
		2: "repetido@example.org",
	} {
		if correo := resultado[proveedorID].Valor; correo == nil || *correo != valor {
			t.Errorf("proveedor %d: correo normalizado=%v, esperado=%q", proveedorID, correo, valor)
		}
	}
}

func TestListarConservaProveedoresCuandoSusContactosSonInvalidos(t *testing.T) {
	nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: `{"Data":[` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":1,"Activo":true},` +
			`{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":2,"Activo":true}` +
			`],"Total":2}`,
	})
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/proveedor/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []proveedorIdentidadCRUD{
				{Id: 1, TerceroId: intRef(100)},
				{Id: 2, TerceroId: intRef(200)},
			}))
		case "/v1/proveedor_natural/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []perfilProveedorCRUD{{Id: 1}, {Id: 2}}))
		case "/v1/proveedor_juridico/":
			_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
		case "/v1/contacto/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []contactoProveedorCRUD{
				contactoOferente(1, 1, 91, "valido@example.org"),
				contactoOferente(2, 1, 91, "inválido"),
				contactoOferente(3, 2, 91, 42),
			}))
		default:
			http.NotFound(w, r)
		}
	})
	nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tercero/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []terceroIdentidadCRUD{
				{Id: 100, NombreCompleto: "Proveedor uno"},
				{Id: 200, NombreCompleto: "Proveedor dos"},
			}))
		case "/v1/datos_identificacion/":
			_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
		case "/v1/info_complementaria_tercero/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []infoComplementariaTerceroCRUD{
				infoComplementariaOferente(t, 1, 100, "DIRECCIÓN", "Grupo_10",
					map[string]any{"Direccion": "Calle válida", "CiudadId": 1}),
				infoComplementariaOferente(t, 2, 100, "DIRECCIÓN", "Grupo_10", nil),
				infoComplementariaOferente(t, 3, 200, "DIRECCIÓN", "Grupo_10",
					map[string]any{"Direccion": ""}),
			}))
		default:
			http.NotFound(w, r)
		}
	})

	resultado, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
	if err != nil {
		t.Fatalf("Listar() no debe fallar por valores de contacto individuales: %v", err)
	}
	if len(resultado.Proveedores) != 2 || len(resultado.IdentidadProveedores) != 2 {
		t.Fatalf("se perdieron proveedores con contactos inválidos: %+v", resultado)
	}
	uno := identidadPorProveedor(t, resultado, 1)
	if uno.NombreCompleto.Estado != models.EstadoDatoDisponible ||
		uno.NombreCompleto.Valor == nil || *uno.NombreCompleto.Valor != "Proveedor uno" ||
		uno.DireccionRegistrada.Estado != models.EstadoDatoAmbiguo ||
		string(uno.DireccionRegistrada.Valor) != "null" ||
		uno.CorreoNotificaciones.Estado != models.EstadoDatoAmbiguo ||
		uno.CorreoNotificaciones.Valor != nil {
		t.Errorf("no se conservaron los campos válidos o la ambigüedad del proveedor 1: %+v", uno)
	}
	dos := identidadPorProveedor(t, resultado, 2)
	if dos.NombreCompleto.Estado != models.EstadoDatoDisponible ||
		dos.NombreCompleto.Valor == nil || *dos.NombreCompleto.Valor != "Proveedor dos" ||
		dos.DireccionRegistrada.Estado != models.EstadoDatoNoDisponible ||
		string(dos.DireccionRegistrada.Valor) != "null" ||
		dos.CorreoNotificaciones.Estado != models.EstadoDatoNoDisponible ||
		dos.CorreoNotificaciones.Valor != nil {
		t.Errorf("no se conservaron los datos válidos del proveedor 2: %+v", dos)
	}
}

func TestListarOferentesSolicitudPaginaDireccionesYContactos(t *testing.T) {
	nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: `{"Data":[{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":1,"Activo":true}],"Total":1}`,
	})

	var offsetsContactos []string
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/proveedor/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, []proveedorIdentidadCRUD{
				{Id: 1, TerceroId: intRef(100)},
			}))
		case "/v1/proveedor_natural/", "/v1/proveedor_juridico/":
			_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
		case "/v1/contacto/":
			offsetsContactos = append(offsetsContactos, r.URL.Query().Get("offset"))
			offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
			if err != nil {
				t.Errorf("offset de contactos inválido: %v", err)
			}
			registros := make([]contactoProveedorCRUD, 0, limitePaginaDatosOferentes)
			start, end := 1, limitePaginaDatosOferentes
			correo := "correo@example.org"
			if offset == limitePaginaDatosOferentes {
				start, end = limitePaginaDatosOferentes+1, limitePaginaDatosOferentes+1
				correo = "no es un correo"
			}
			for id := start; id <= end; id++ {
				registros = append(registros, contactoOferente(id, 1, 91, correo))
			}
			_, _ = io.WriteString(w, respuestaCRUDListaConTotal(t, registros, limitePaginaDatosOferentes+1))
		default:
			http.NotFound(w, r)
		}
	})

	var offsetsDirecciones []string
	nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tercero/":
			_, _ = io.WriteString(w, `[{"Id":100,"NombreCompleto":"Tercero"}]`)
		case "/v1/datos_identificacion/":
			_, _ = io.WriteString(w, `[]`)
		case "/v1/info_complementaria_tercero/":
			offsetsDirecciones = append(offsetsDirecciones, r.URL.Query().Get("offset"))
			offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
			if err != nil {
				t.Errorf("offset de direcciones inválido: %v", err)
			}
			registros := make([]infoComplementariaTerceroCRUD, 0, limitePaginaDatosOferentes)
			if offset == 0 {
				for id := 1; id <= limitePaginaDatosOferentes; id++ {
					registros = append(registros, infoComplementariaOferente(
						t, id, 100, "OTRO_DATO", "Grupo_10", map[string]any{"Dato": id},
					))
				}
			} else if offset == limitePaginaDatosOferentes {
				registros = append(registros, infoComplementariaOferente(
					t, limitePaginaDatosOferentes+1, 100, "DIRECCIÓN", "Grupo_10",
					map[string]any{"Direccion": "Calle paginada"}),
				)
			} else {
				t.Errorf("offset de direcciones inesperado: %d", offset)
			}
			_, _ = io.WriteString(w, respuestaCRUDLista(t, registros))
		default:
			http.NotFound(w, r)
		}
	})

	resultado, err := NewOferentesSolicitudService(
		resolverParametroOferentesFalso{id: 91},
	).Listar(context.Background(), 42)
	if err != nil {
		t.Fatalf("Listar() error = %v", err)
	}
	if strings.Join(offsetsDirecciones, ",") != "0,100" {
		t.Fatalf("offsets de direcciones = %v", offsetsDirecciones)
	}
	if strings.Join(offsetsContactos, ",") != "0,100" {
		t.Fatalf("offsets de contactos = %v", offsetsContactos)
	}
	identidad := identidadPorProveedor(t, resultado, 1)
	if identidad.DireccionRegistrada.Estado != models.EstadoDatoDisponible ||
		identidad.CorreoNotificaciones.Estado != models.EstadoDatoAmbiguo {
		t.Fatalf("resultado de las páginas = %+v", identidad)
	}
}

func TestConsultarDireccionesRechazaPaginasRepetidasYSinAvance(t *testing.T) {
	for _, prueba := range []struct {
		nombre              string
		limiteSegundaPagina int
	}{
		{
			nombre:              "página completa repetida",
			limiteSegundaPagina: limitePaginaDatosOferentes,
		},
		{
			nombre:              "página parcial sin avance",
			limiteSegundaPagina: limitePaginaDatosOferentes / 2,
		},
	} {
		t.Run(prueba.nombre, func(t *testing.T) {
			var offsets []string
			nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path != "/v1/info_complementaria_tercero/" {
					http.NotFound(w, r)
					return
				}

				offset := r.URL.Query().Get("offset")
				offsets = append(offsets, offset)
				registros := make([]infoComplementariaTerceroCRUD, 0, limitePaginaDatosOferentes)
				switch offset {
				case "0":
					for id := 1; id <= limitePaginaDatosOferentes; id++ {
						registros = append(registros, infoComplementariaOferente(
							t, id, 100, "OTRO_DATO", "Grupo_10",
							map[string]any{"Dato": id},
						))
					}
				case "100":
					for id := 1; id <= prueba.limiteSegundaPagina; id++ {
						registros = append(registros, infoComplementariaOferente(
							t, id, 100, "OTRO_DATO", "Grupo_10",
							map[string]any{"Dato": id},
						))
					}
				case "200":
				default:
					t.Errorf("offset inesperado: %s", offset)
				}
				_, _ = io.WriteString(w, respuestaCRUDLista(t, registros))
			})

			resultado, err := nuevoServicioOferentesSolicitud().consultarDirecciones(
				context.Background(),
				[]int{100},
			)
			var solicitudErr *SolicitudError
			if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway {
				t.Fatalf("error = %v, se esperaba error de dependencia 502", err)
			}
			if resultado != nil {
				t.Fatalf("no debe devolverse un resultado parcial: %+v", resultado)
			}
			if strings.Join(offsets, ",") != "0,100" {
				t.Fatalf("la paginación no se detuvo al detectar falta de avance: %v", offsets)
			}
		})
	}
}

func TestConsultarDireccionesPermiteSolapamientoConProgresoSinDuplicarDireccion(t *testing.T) {
	var offsets []string
	nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/v1/info_complementaria_tercero/" {
			http.NotFound(w, r)
			return
		}

		offset := r.URL.Query().Get("offset")
		offsets = append(offsets, offset)
		registros := make([]infoComplementariaTerceroCRUD, 0, limitePaginaDatosOferentes)
		switch offset {
		case "0":
			for id := 1; id <= limitePaginaDatosOferentes; id++ {
				codigo := "OTRO_DATO"
				dato := any(map[string]any{"Dato": id})
				if id == limitePaginaDatosOferentes {
					codigo = "DIRECCIÓN"
					dato = map[string]any{"Direccion": "Calle de prueba"}
				}
				registros = append(registros, infoComplementariaOferente(
					t, id, 100, codigo, "Grupo_10", dato,
				))
			}
		case "100":
			for id := limitePaginaDatosOferentes; id < limitePaginaDatosOferentes*2; id++ {
				codigo := "OTRO_DATO"
				dato := any(map[string]any{"Dato": id})
				if id == limitePaginaDatosOferentes {
					codigo = "DIRECCIÓN"
					dato = map[string]any{"Direccion": "Calle de prueba"}
				}
				registros = append(registros, infoComplementariaOferente(
					t, id, 100, codigo, "Grupo_10", dato,
				))
			}
		case "200":
		default:
			t.Errorf("offset inesperado: %s", offset)
		}
		_, _ = io.WriteString(w, respuestaCRUDLista(t, registros))
	})

	resultado, err := nuevoServicioOferentesSolicitud().consultarDirecciones(
		context.Background(),
		[]int{100},
	)
	if err != nil {
		t.Fatalf("consultarDirecciones() error = %v", err)
	}
	if strings.Join(offsets, ",") != "0,100,200" {
		t.Fatalf("offsets de direcciones = %v", offsets)
	}
	direccion := resultado[100]
	if direccion.Estado != models.EstadoDatoDisponible {
		t.Fatalf("la dirección repetida en el solapamiento no debe ser ambigua: %+v", direccion)
	}
	var dato map[string]any
	if err := json.Unmarshal(direccion.Valor, &dato); err != nil {
		t.Fatalf("dato de dirección inválido: %v", err)
	}
	if dato["Direccion"] != "Calle de prueba" {
		t.Fatalf("se seleccionó una dirección inesperada: %#v", dato)
	}
}

func TestListarOferentesSolicitudErroresDireccionYCorreoSonBadGateway(t *testing.T) {
	pruebas := []struct {
		nombre         string
		errorParametro error
		errorDireccion bool
		errorContacto  bool
	}{
		{nombre: "error de catálogo", errorParametro: errors.New("parámetros no disponible")},
		{nombre: "error al consultar dirección", errorDireccion: true},
		{nombre: "error al consultar contacto", errorContacto: true},
	}

	for _, prueba := range pruebas {
		t.Run(prueba.nombre, func(t *testing.T) {
			nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
				status: http.StatusOK,
				cuerpo: `{"Data":[{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":1,"Activo":true}],"Total":1}`,
			})
			nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/v1/proveedor/":
					_, _ = io.WriteString(w, `{"Data":[{"Id":1,"TerceroId":{"Id":100}}],"Total":1}`)
				case "/v1/proveedor_natural/", "/v1/proveedor_juridico/":
					_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
				case "/v1/contacto/":
					if prueba.errorContacto {
						w.WriteHeader(http.StatusServiceUnavailable)
						_, _ = io.WriteString(w, `{"Message":"no disponible"}`)
						return
					}
					_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
				default:
					http.NotFound(w, r)
				}
			})
			nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/v1/tercero/":
					_, _ = io.WriteString(w, `[{"Id":100,"NombreCompleto":"Tercero"}]`)
				case "/v1/datos_identificacion/":
					_, _ = io.WriteString(w, `[]`)
				case "/v1/info_complementaria_tercero/":
					if prueba.errorDireccion {
						w.WriteHeader(http.StatusServiceUnavailable)
						_, _ = io.WriteString(w, `{"Message":"no disponible"}`)
						return
					}
					_, _ = io.WriteString(w, `[]`)
				default:
					http.NotFound(w, r)
				}
			})

			servicio := NewOferentesSolicitudService(resolverParametroOferentesFalso{
				id: 91, error: prueba.errorParametro,
			})
			resultado, err := servicio.Listar(context.Background(), 42)
			var solicitudErr *SolicitudError
			if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway {
				t.Fatalf("error = %v, esperado 502", err)
			}
			if resultado.Proveedores != nil || resultado.IdentidadProveedores != nil {
				t.Fatalf("se devolvió una respuesta parcial: %+v", resultado)
			}
		})
	}
}

func TestListarOferentesSolicitudPaginaIdentificacionesNIT(t *testing.T) {
	asociaciones := make([]relacionSolicitudProveedor, limitePaginaIdentificaciones)
	proveedores := make([]proveedorIdentidadCRUD, limitePaginaIdentificaciones)
	terceros := make([]terceroIdentidadCRUD, limitePaginaIdentificaciones)
	for i := 1; i <= limitePaginaIdentificaciones; i++ {
		terceroID := 1000 + i
		asociaciones[i-1] = relacionSolicitudProveedor{
			MstSolicitudCotizacionId: &referencia{Id: 42},
			ProveedorId:              i,
			Activo:                   true,
		}
		proveedores[i-1] = proveedorIdentidadCRUD{Id: i, TerceroId: &terceroID}
		terceros[i-1] = terceroIdentidadCRUD{Id: terceroID, NombreCompleto: "Tercero"}
	}

	nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: respuestaCRUDLista(t, asociaciones),
	})

	var offsets, limites []string
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/proveedor/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, proveedores))
		case "/v1/proveedor_natural/", "/v1/proveedor_juridico/":
			_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
		case "/v1/contacto/":
			_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
		default:
			http.NotFound(w, r)
		}
	})
	nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tercero/":
			_, _ = io.WriteString(w, respuestaCRUDLista(t, terceros))
		case "/v1/datos_identificacion/":
			offsets = append(offsets, r.URL.Query().Get("offset"))
			limites = append(limites, r.URL.Query().Get("limit"))
			offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
			if err != nil {
				t.Errorf("offset inválido: %v", err)
			}
			registros := make([]identificacionProveedorCRUD, 0, limitePaginaIdentificaciones)
			if offset == 0 {
				for id := 1; id <= limitePaginaIdentificaciones; id++ {
					registros = append(registros, identificacionProveedorCRUD{
						Id:              id,
						TerceroId:       &referenciaIdentidadCRUD{Id: 1000 + id},
						TipoDocumentoId: &tipoDocumentoIdentidadCRUD{CodigoAbreviacion: "NIT"},
						Numero:          strconv.Itoa(id),
						Activo:          true,
					})
				}
			} else if offset == limitePaginaIdentificaciones {
				registros = append(registros, identificacionProveedorCRUD{
					Id:              limitePaginaIdentificaciones + 1,
					TerceroId:       &referenciaIdentidadCRUD{Id: 1001},
					TipoDocumentoId: &tipoDocumentoIdentidadCRUD{CodigoAbreviacion: "NIT"},
					Numero:          strconv.Itoa(limitePaginaIdentificaciones + 1),
					Activo:          true,
				})
			} else {
				t.Errorf("offset inesperado: %d", offset)
			}
			_, _ = io.WriteString(w, respuestaCRUDLista(t, registros))
		case "/v1/info_complementaria_tercero/":
			_, _ = io.WriteString(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	})

	resultado, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
	if err != nil {
		t.Fatalf("Listar() error = %v", err)
	}
	if len(offsets) != 2 || offsets[0] != "0" || offsets[1] != "100" {
		t.Fatalf("offsets de identificaciones = %v", offsets)
	}
	if len(limites) != 2 || limites[0] != "100" || limites[1] != "100" {
		t.Fatalf("límites de identificaciones = %v, esperados 100 por página", limites)
	}
	identidad := identidadPorProveedor(t, resultado, 1)
	if identidad.Documento.Estado != models.EstadoDatoAmbiguo {
		t.Fatalf("el NIT de la segunda página debe volver ambiguo al proveedor 1: %+v", identidad)
	}
	identidadSiguiente := identidadPorProveedor(t, resultado, 2)
	if identidadSiguiente.Documento.Estado != models.EstadoDatoDisponible {
		t.Fatalf("el proveedor 2 debe conservar el único NIT de su tercero: %+v", identidadSiguiente)
	}
}

func TestListarOferentesSolicitudInterpretaSentinelaIdentificacionVacia(t *testing.T) {
	nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
		status: http.StatusOK,
		cuerpo: `{"Data":[{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":1,"Activo":true}],"Total":1}`,
	})
	nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/proveedor/":
			_, _ = io.WriteString(w, `{"Data":[{"Id":1,"TerceroId":101}],"Total":1}`)
		case "/v1/proveedor_natural/", "/v1/proveedor_juridico/":
			_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
		case "/v1/contacto/":
			_, _ = io.WriteString(w, `{"Data":[],"Total":0}`)
		default:
			http.NotFound(w, r)
		}
	})

	var queryIdentificacion string
	nuevoCRUDIdentidadFalso(t, claveHostTerceros, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tercero/":
			_, _ = io.WriteString(w, `[{"Id":101,"NombreCompleto":"Tercero"}]`)
		case "/v1/info_complementaria_tercero/":
			_, _ = io.WriteString(w, `[]`)
		case "/v1/datos_identificacion/":
			queryIdentificacion = r.URL.Query().Get("query")
			_, _ = io.WriteString(w, `[{}]`)
		default:
			http.NotFound(w, r)
		}
	})

	resultado, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
	if err != nil {
		t.Fatalf("la respuesta [{{}}] debe significar ausencia de NIT, no error: %v", err)
	}
	if queryIdentificacion != "TerceroId.Id__in:101,Activo:true,TipoDocumentoId.CodigoAbreviacion:NIT" {
		t.Fatalf("filtro relacional multivalor = %q", queryIdentificacion)
	}
	identidad := identidadPorProveedor(t, resultado, 1)
	if identidad.Documento.Estado != models.EstadoDatoNoDisponible || identidad.Documento.Numero != nil {
		t.Fatalf("sentinela no normalizado como ausencia de NIT: %+v", identidad.Documento)
	}
	if identidad.DireccionRegistrada.Estado != models.EstadoDatoNoDisponible ||
		identidad.CorreoNotificaciones.Estado != models.EstadoDatoNoDisponible {
		t.Fatalf("las listas vacías deben representar ausencia de dirección y correo: %+v", identidad)
	}
}

func TestListarOferentesSolicitudErroresDeDependenciasSonBadGateway(t *testing.T) {
	pruebas := []struct {
		nombre string
		status int
		cuerpo string
		cerrar bool
	}{
		{nombre: "HTTP", status: http.StatusServiceUnavailable, cuerpo: `{"error":"no disponible"}`},
		{nombre: "decodificación", status: http.StatusOK, cuerpo: `{no es JSON`},
		{nombre: "transporte", cerrar: true},
	}
	for _, prueba := range pruebas {
		t.Run(prueba.nombre, func(t *testing.T) {
			nuevoCRUDOferentesSolicitudFalso(t, &crudOferentesSolicitudFalso{
				status: http.StatusOK,
				cuerpo: `{"Data":[{"MstSolicitudCotizacionId":{"Id":42},"ProveedorId":1,"Activo":true}],"Total":1}`,
			})
			servidor := nuevoCRUDIdentidadFalso(t, claveHostProveedores, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(prueba.status)
				_, _ = io.WriteString(w, prueba.cuerpo)
			})
			if prueba.cerrar {
				servidor.Close()
			}

			resultado, err := nuevoServicioOferentesSolicitud().Listar(context.Background(), 42)
			var solicitudErr *SolicitudError
			if !errors.As(err, &solicitudErr) || solicitudErr.StatusCode != http.StatusBadGateway {
				t.Fatalf("error = %v, esperado 502", err)
			}
			if resultado.Proveedores != nil || resultado.IdentidadProveedores != nil {
				t.Fatalf("se devolvió una respuesta parcial: %+v", resultado)
			}
		})
	}
}

func intRef(value int) *int {
	return &value
}

func floatRef(value float64) *float64 {
	return &value
}
