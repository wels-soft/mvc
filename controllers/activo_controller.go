package controllers

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wels-soft/mvc/models"
)

// TrazaMVC representa la evidencia en tiempo real del flujo Modelo-Vista-Controlador en una petición.
type TrazaMVC struct {
	MetodoHTTP  string `json:"metodo_http"`
	RutaHTTP    string `json:"ruta_http"`
	Vista       string `json:"vista"`
	Controlador string `json:"controlador"`
	Modelo      string `json:"modelo"`
	ConsultaSQL string `json:"consulta_sql"`
	Timestamp   string `json:"timestamp"`
	Mensaje     string `json:"mensaje"`
	EsError     bool   `json:"es_error"`
}

// VistaDatos agrupa el contexto completo entregado por el Controlador a la plantilla HTML (Capa Vista).
type VistaDatos struct {
	Stats      models.DashboardStats
	Activos    []models.Activo
	Categorias []string
	Estados    []string
	Traza      TrazaMVC
	Alerta     string
	TipoAlerta string
}

// ActivoController coordina las peticiones HTTP, validaciones de negocio, trazabilidad MVC y respuestas HTML/JSON.
// Cumple estrictamente la separación de responsabilidades: cero código SQL en esta capa.
type ActivoController struct {
	Model *models.ActivoModel
	Tmpl  *template.Template

	mu             sync.Mutex
	trazaPendiente *TrazaMVC
	alertaFlash    string
	tipoFlash      string
}

// NewActivoController inicializa el controlador cargando y compilando la plantilla de la Capa Vista.
func NewActivoController(model *models.ActivoModel, rutaVista string) (*ActivoController, error) {
	funcs := template.FuncMap{
		"moneda": func(v float64) string {
			negativo := v < 0
			if negativo {
				v = -v
			}
			partes := strings.Split(fmt.Sprintf("%.2f", v), ".")
			entero := partes[0]
			var conComas strings.Builder
			for i, c := range entero {
				if i > 0 && (len(entero)-i)%3 == 0 {
					conComas.WriteByte(',')
				}
				conComas.WriteRune(c)
			}
			if negativo {
				return "-$" + conComas.String() + "." + partes[1]
			}
			return "$" + conComas.String() + "." + partes[1]
		},
		"badgeEstado": func(estado string) string {
			switch estado {
			case "Operativo":
				return "badge-operativo"
			case "En Mantenimiento":
				return "badge-mantenimiento"
			case "Dañado":
				return "badge-danado"
			case "Dado de Baja":
				return "badge-baja"
			default:
				return "badge-neutral"
			}
		},
	}

	tmpl, err := template.New("index.html").Funcs(funcs).ParseFiles(rutaVista)
	if err != nil {
		return nil, err
	}

	return &ActivoController{
		Model: model,
		Tmpl:  tmpl,
	}, nil
}

func (c *ActivoController) registrarTraza(t TrazaMVC) {
	log.Printf("[MVC TRACE] Vista: %s -> Controlador: %s -> Modelo: %s -> SQL: %s",
		t.Vista, t.Controlador, t.Modelo, t.ConsultaSQL)
}

func (c *ActivoController) guardarFlash(traza TrazaMVC, alerta, tipo string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	copia := traza
	c.trazaPendiente = &copia
	c.alertaFlash = alerta
	c.tipoFlash = tipo
}

func (c *ActivoController) consumirFlash() (*TrazaMVC, string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.trazaPendiente == nil {
		return nil, "", ""
	}
	t := c.trazaPendiente
	alerta := c.alertaFlash
	tipo := c.tipoFlash
	c.trazaPendiente = nil
	c.alertaFlash = ""
	c.tipoFlash = ""
	return t, alerta, tipo
}

// Index atiende GET / y renderiza la vista principal con el Dashboard Ejecutivo, Inventario e Inspector MVC.
func (c *ActivoController) Index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	activos, sqlActivos, err := c.Model.ListarActivos()
	if err != nil {
		http.Error(w, "Error al consultar activos: "+err.Error(), http.StatusInternalServerError)
		return
	}

	stats, sqlStats, err := c.Model.ObtenerEstadisticasDashboard()
	if err != nil {
		http.Error(w, "Error al calcular estadísticas del dashboard: "+err.Error(), http.StatusInternalServerError)
		return
	}

	trazaFlash, alerta, tipoAlerta := c.consumirFlash()
	var trazaActual TrazaMVC
	if trazaFlash != nil {
		trazaActual = *trazaFlash
	} else {
		trazaActual = TrazaMVC{
			MetodoHTTP:  http.MethodGet,
			RutaHTTP:    "/",
			Vista:       "views/index.html",
			Controlador: "controllers/activo_controller.go :: ActivoController.Index()",
			Modelo:      "models/activo_model.go :: ListarActivos() + ObtenerEstadisticasDashboard()",
			ConsultaSQL: sqlActivos + " | " + sqlStats,
			Timestamp:   time.Now().Format("2006-01-02 15:04:05"),
			Mensaje:     "Carga de inventario y cálculo lineal NIC 16 completados",
		}
		c.registrarTraza(trazaActual)
	}

	c.renderizarVista(w, http.StatusOK, VistaDatos{
		Stats:      stats,
		Activos:    activos,
		Categorias: models.CategoriasPermitidas,
		Estados:    models.EstadosPermitidos,
		Traza:      trazaActual,
		Alerta:     alerta,
		TipoAlerta: tipoAlerta,
	})
}

// CrearActivo atiende POST /activos, valida los datos de entrada y delega la inserción al Modelo.
func (c *ActivoController) CrearActivo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "No fue posible procesar el formulario enviado.")
		return
	}

	codigoQR := strings.TrimSpace(r.FormValue("codigo_qr"))
	nombre := strings.TrimSpace(r.FormValue("nombre"))
	categoria := strings.TrimSpace(r.FormValue("categoria"))
	estado := strings.TrimSpace(r.FormValue("estado"))
	custodio := strings.TrimSpace(r.FormValue("custodio"))

	if codigoQR == "" || len(codigoQR) > 50 {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "El Código QR es obligatorio y debe tener máximo 50 caracteres.")
		return
	}
	if nombre == "" || len(nombre) > 150 {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "El Nombre del activo es obligatorio y debe tener máximo 150 caracteres.")
		return
	}
	if !esValorPermitido(categoria, models.CategoriasPermitidas) {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "La Categoría seleccionada no pertenece al catálogo NIC 16.")
		return
	}
	if !esValorPermitido(estado, models.EstadosPermitidos) {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "El Estado operativo seleccionado no es válido.")
		return
	}
	if custodio == "" || len(custodio) > 100 {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "El nombre del Custodio es obligatorio (máximo 100 caracteres).")
		return
	}

	costoInicial, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("costo_inicial")), 64)
	if err != nil || costoInicial <= 0 {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "El Costo Inicial debe ser un número positivo mayor a cero.")
		return
	}

	valorResidual, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("valor_residual")), 64)
	if err != nil || valorResidual < 0 || valorResidual > costoInicial {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "El Valor Residual debe ser mayor o igual a 0 y no puede superar el Costo Inicial.")
		return
	}

	vidaUtilAnios, err := strconv.Atoi(strings.TrimSpace(r.FormValue("vida_util_anios")))
	if err != nil || vidaUtilAnios <= 0 || vidaUtilAnios > 100 {
		c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "La Vida Útil (años) debe ser un entero positivo entre 1 y 100.")
		return
	}

	mesesUso := 0
	if rawMeses := strings.TrimSpace(r.FormValue("meses_uso")); rawMeses != "" {
		mesesUso, err = strconv.Atoi(rawMeses)
		if err != nil || mesesUso < 0 {
			c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "Los Meses de Uso deben ser un número entero mayor o igual a 0.")
			return
		}
	}

	reparaciones := 0
	if rawRep := strings.TrimSpace(r.FormValue("reparaciones")); rawRep != "" {
		reparaciones, err = strconv.Atoi(rawRep)
		if err != nil || reparaciones < 0 {
			c.responderErrorVista(w, http.MethodPost, "/activos", "ActivoController.CrearActivo()", "El número de Reparaciones debe ser un entero mayor o igual a 0.")
			return
		}
	}

	nuevo := models.Activo{
		CodigoQR:      codigoQR,
		Nombre:        nombre,
		Categoria:     categoria,
		Estado:        estado,
		CostoInicial:  costoInicial,
		ValorResidual: valorResidual,
		VidaUtilAnios: vidaUtilAnios,
		MesesUso:      mesesUso,
		Reparaciones:  reparaciones,
		Custodio:      custodio,
	}

	sqlEjecutado, err := c.Model.CrearActivo(nuevo)
	traza := TrazaMVC{
		MetodoHTTP:  http.MethodPost,
		RutaHTTP:    "/activos",
		Vista:       "views/index.html",
		Controlador: "controllers/activo_controller.go :: ActivoController.CrearActivo()",
		Modelo:      "models/activo_model.go :: ActivoModel.CrearActivo(activo)",
		ConsultaSQL: sqlEjecutado,
		Timestamp:   time.Now().Format("2006-01-02 15:04:05"),
	}

	if err != nil {
		traza.EsError = true
		traza.Mensaje = "Error de persistencia en PostgreSQL (verifique que el Código QR no esté duplicado)"
		c.registrarTraza(traza)
		c.guardarFlash(traza, "No se pudo registrar el activo: "+err.Error(), "error")
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	traza.Mensaje = fmt.Sprintf("Activo %q (%s) registrado correctamente", nuevo.Nombre, nuevo.CodigoQR)
	c.registrarTraza(traza)
	c.guardarFlash(traza, fmt.Sprintf("Activo fijo %s (%s) dado de alta exitosamente.", nuevo.Nombre, nuevo.CodigoQR), "exito")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// RegistrarReparacion atiende POST /activos/reparar e incrementa en +1 las reparaciones del activo.
func (c *ActivoController) RegistrarReparacion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	id, err := strconv.Atoi(strings.TrimSpace(r.FormValue("id")))
	if err != nil || id <= 0 {
		c.responderErrorVista(w, http.MethodPost, "/activos/reparar", "ActivoController.RegistrarReparacion()", "El identificador numérico (ID) del activo no es válido.")
		return
	}

	sqlEjecutado, err := c.Model.RegistrarReparacion(id)
	traza := TrazaMVC{
		MetodoHTTP:  http.MethodPost,
		RutaHTTP:    "/activos/reparar",
		Vista:       "views/index.html",
		Controlador: "controllers/activo_controller.go :: ActivoController.RegistrarReparacion()",
		Modelo:      fmt.Sprintf("models/activo_model.go :: ActivoModel.RegistrarReparacion(%d)", id),
		ConsultaSQL: sqlEjecutado,
		Timestamp:   time.Now().Format("2006-01-02 15:04:05"),
	}

	if err != nil {
		traza.EsError = true
		traza.Mensaje = err.Error()
		c.registrarTraza(traza)
		c.guardarFlash(traza, "Error al registrar reparación: "+err.Error(), "error")
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	traza.Mensaje = fmt.Sprintf("Incremento +1 reparación aplicado al activo ID #%d", id)
	c.registrarTraza(traza)
	c.guardarFlash(traza, fmt.Sprintf("Se registró +1 intervención de mantenimiento para el activo #%d.", id), "exito")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// CambiarEstado atiende POST /activos/estado y actualiza la condición operativa del activo fijo.
func (c *ActivoController) CambiarEstado(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	id, err := strconv.Atoi(strings.TrimSpace(r.FormValue("id")))
	if err != nil || id <= 0 {
		c.responderErrorVista(w, http.MethodPost, "/activos/estado", "ActivoController.CambiarEstado()", "El identificador numérico (ID) del activo no es válido.")
		return
	}

	nuevoEstado := strings.TrimSpace(r.FormValue("estado"))
	if !esValorPermitido(nuevoEstado, models.EstadosPermitidos) {
		c.responderErrorVista(w, http.MethodPost, "/activos/estado", "ActivoController.CambiarEstado()", "El estado solicitado no pertenece al catálogo permitido.")
		return
	}

	sqlEjecutado, err := c.Model.CambiarEstado(id, nuevoEstado)
	traza := TrazaMVC{
		MetodoHTTP:  http.MethodPost,
		RutaHTTP:    "/activos/estado",
		Vista:       "views/index.html",
		Controlador: "controllers/activo_controller.go :: ActivoController.CambiarEstado()",
		Modelo:      fmt.Sprintf("models/activo_model.go :: ActivoModel.CambiarEstado(%d, %q)", id, nuevoEstado),
		ConsultaSQL: sqlEjecutado,
		Timestamp:   time.Now().Format("2006-01-02 15:04:05"),
	}

	if err != nil {
		traza.EsError = true
		traza.Mensaje = err.Error()
		c.registrarTraza(traza)
		c.guardarFlash(traza, "Error al cambiar estado: "+err.Error(), "error")
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	traza.Mensaje = fmt.Sprintf("Estado del activo ID #%d actualizado a %q", id, nuevoEstado)
	c.registrarTraza(traza)
	c.guardarFlash(traza, fmt.Sprintf("Estado del activo #%d actualizado a «%s».", id, nuevoEstado), "exito")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// APIListarActivos atiende GET /api/activos exponiendo el inventario completo con cálculos NIC 16 en formato JSON.
func (c *ActivoController) APIListarActivos(w http.ResponseWriter, r *http.Request) {
	configurarCabecerasCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		responderJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Método no permitido"})
		return
	}

	activos, sqlEjecutado, err := c.Model.ListarActivos()
	traza := TrazaMVC{
		MetodoHTTP:  http.MethodGet,
		RutaHTTP:    "/api/activos",
		Vista:       "JSON REST Payload (Angular/TypeScript Consumer)",
		Controlador: "controllers/activo_controller.go :: ActivoController.APIListarActivos()",
		Modelo:      "models/activo_model.go :: ActivoModel.ListarActivos()",
		ConsultaSQL: sqlEjecutado,
		Timestamp:   time.Now().Format("2006-01-02 15:04:05"),
	}

	if err != nil {
		traza.EsError = true
		traza.Mensaje = err.Error()
		c.registrarTraza(traza)
		responderJSON(w, http.StatusInternalServerError, map[string]any{
			"error":     "Error al obtener listado de activos",
			"detalle":   err.Error(),
			"traza_mvc": traza,
		})
		return
	}

	traza.Mensaje = fmt.Sprintf("Serializados %d activos fijos en JSON", len(activos))
	c.registrarTraza(traza)

	responderJSON(w, http.StatusOK, map[string]any{
		"total":     len(activos),
		"activos":   activos,
		"traza_mvc": traza,
	})
}

// APIObtenerDashboard atiende GET /api/dashboard exponiendo los KPIs y distribuciones en formato JSON.
func (c *ActivoController) APIObtenerDashboard(w http.ResponseWriter, r *http.Request) {
	configurarCabecerasCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		responderJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Método no permitido"})
		return
	}

	stats, sqlEjecutado, err := c.Model.ObtenerEstadisticasDashboard()
	traza := TrazaMVC{
		MetodoHTTP:  http.MethodGet,
		RutaHTTP:    "/api/dashboard",
		Vista:       "JSON REST Payload (Angular/TypeScript Consumer)",
		Controlador: "controllers/activo_controller.go :: ActivoController.APIObtenerDashboard()",
		Modelo:      "models/activo_model.go :: ActivoModel.ObtenerEstadisticasDashboard()",
		ConsultaSQL: sqlEjecutado,
		Timestamp:   time.Now().Format("2006-01-02 15:04:05"),
	}

	if err != nil {
		traza.EsError = true
		traza.Mensaje = err.Error()
		c.registrarTraza(traza)
		responderJSON(w, http.StatusInternalServerError, map[string]any{
			"error":     "Error al calcular métricas del dashboard",
			"detalle":   err.Error(),
			"traza_mvc": traza,
		})
		return
	}

	traza.Mensaje = "Indicadores ejecutivos NIC 16 consolidados exitosamente"
	c.registrarTraza(traza)

	responderJSON(w, http.StatusOK, map[string]any{
		"dashboard": stats,
		"traza_mvc": traza,
	})
}

func (c *ActivoController) responderErrorVista(w http.ResponseWriter, metodo, ruta, metodoCtrl, mensajeError string) {
	activos, _, _ := c.Model.ListarActivos()
	stats, _, _ := c.Model.ObtenerEstadisticasDashboard()

	traza := TrazaMVC{
		MetodoHTTP:  metodo,
		RutaHTTP:    ruta,
		Vista:       "views/index.html",
		Controlador: "controllers/activo_controller.go :: " + metodoCtrl,
		Modelo:      "[Sin invocación al Modelo - Petición detenida por validación en Controlador]",
		ConsultaSQL: "[Ninguna consulta SQL ejecutada]",
		Timestamp:   time.Now().Format("2006-01-02 15:04:05"),
		Mensaje:     mensajeError,
		EsError:     true,
	}
	c.registrarTraza(traza)

	c.renderizarVista(w, http.StatusBadRequest, VistaDatos{
		Stats:      stats,
		Activos:    activos,
		Categorias: models.CategoriasPermitidas,
		Estados:    models.EstadosPermitidos,
		Traza:      traza,
		Alerta:     mensajeError,
		TipoAlerta: "error",
	})
}

func (c *ActivoController) renderizarVista(w http.ResponseWriter, statusCode int, datos VistaDatos) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	if err := c.Tmpl.Execute(w, datos); err != nil {
		log.Printf("[ERROR VISTA] Fallo al renderizar views/index.html: %v", err)
	}
}

func configurarCabecerasCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
}

func responderJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		log.Printf("[ERROR JSON] Fallo al serializar respuesta: %v", err)
	}
}

func esValorPermitido(valor string, catalogo []string) bool {
	for _, item := range catalogo {
		if valor == item {
			return true
		}
	}
	return false
}
