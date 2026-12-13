package controllers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wels-soft/mvc/models"
)

const nombreCookieFlash = "mvc_flash"

// TrazaMVC contiene la información técnica mostrada en el botón desplegable "Inspector MVC".
type TrazaMVC struct {
	MetodoHTTP     string `json:"metodo_http"`
	RutaHTTP       string `json:"ruta_http"`
	Vista          string `json:"vista"`
	Controlador    string `json:"controlador"`
	Modelo         string `json:"modelo"`
	TransaccionSQL string `json:"transaccion_sql"`
	Timestamp      string `json:"timestamp"`
	EsTransaccion  bool   `json:"es_transaccion"`
	EsError        bool   `json:"es_error"`
}

type flashCookie struct {
	Traza      TrazaMVC `json:"traza"`
	Alerta     string   `json:"alerta"`
	TipoAlerta string   `json:"tipo_alerta"`
}

// ContextoVista agrupa los datos compartidos y específicos entregados por el Controlador a las plantillas HTML.
type ContextoVista struct {
	TituloPagina      string
	PestanaActiva     string
	CategoriasNav     []models.CategoriaSRI
	Dashboard         models.DashboardData
	CategoriaActual   models.CategoriaSRI
	Activos           []models.Activo
	SubtotalCategoria float64
	FechaHoy          string
	Traza             TrazaMVC
	Alerta            string
	TipoAlerta        string
}

// ActivoController gestiona las peticiones HTTP del patrón MVC sin contener ninguna sentencia SQL.
type ActivoController struct {
	Model         *models.ActivoModel
	TmplDashboard *template.Template
	TmplCategoria *template.Template
}

// NewActivoController compila las plantillas modulares (layout + dashboard y layout + categoria).
func NewActivoController(model *models.ActivoModel, dirVistas string) (*ActivoController, error) {
	funcs := template.FuncMap{
		"moneda":   formatearMoneda,
		"decimal2": func(v float64) string { return fmt.Sprintf("%.2f", v) },
		"fechaCorta": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			return t.Format("02/01/2006")
		},
		"fechaHora": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			return t.Format("02/01/2006 15:04:05")
		},
		"derefID": func(id *int) string {
			if id == nil {
				return "—"
			}
			return fmt.Sprintf("#%d", *id)
		},
		"badgeAccion": func(accion string) string {
			switch accion {
			case "CREAR":
				return "badge-crear"
			case "EDITAR":
				return "badge-editar"
			case "ELIMINAR":
				return "badge-eliminar"
			default:
				return "badge-neutral"
			}
		},
	}

	rutaLayout := filepath.Join(dirVistas, "layout.html")
	rutaDashboard := filepath.Join(dirVistas, "dashboard.html")
	rutaCategoria := filepath.Join(dirVistas, "categoria.html")

	tmplDash, err := template.New("layout.html").Funcs(funcs).ParseFiles(rutaLayout, rutaDashboard)
	if err != nil {
		return nil, fmt.Errorf("error compilando vista dashboard: %w", err)
	}

	tmplCat, err := template.New("layout.html").Funcs(funcs).ParseFiles(rutaLayout, rutaCategoria)
	if err != nil {
		return nil, fmt.Errorf("error compilando vista categoría: %w", err)
	}

	return &ActivoController{
		Model:         model,
		TmplDashboard: tmplDash,
		TmplCategoria: tmplCat,
	}, nil
}

// Dashboard atiende GET / y presenta la vista principal ejecutiva en cero o con datos reales.
func (c *ActivoController) Dashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	dash, sqlEjecutado, err := c.Model.ObtenerDashboard(15)
	if err != nil {
		http.Error(w, "Error al cargar el Dashboard: "+err.Error(), http.StatusInternalServerError)
		return
	}

	flash := leerYLimpiarFlash(w, r)
	var traza TrazaMVC
	var alerta, tipoAlerta string

	if flash != nil {
		traza = flash.Traza
		alerta = flash.Alerta
		tipoAlerta = flash.TipoAlerta
	} else {
		traza = TrazaMVC{
			MetodoHTTP:     http.MethodGet,
			RutaHTTP:       "/",
			Vista:          "views/layout.html + views/dashboard.html",
			Controlador:    "ActivoController.Dashboard()",
			Modelo:         "ActivoModel.ObtenerDashboard(15)",
			TransaccionSQL: sqlEjecutado,
			Timestamp:      time.Now().Format("02/01/2006 15:04:05"),
			EsTransaccion:  false,
		}
		registrarLogMVC(traza)
	}

	ctx := ContextoVista{
		TituloPagina:  "Dashboard Ejecutivo | Control de Activos Fijos MVC",
		PestanaActiva: "dashboard",
		CategoriasNav: models.CatalogoCategorias,
		Dashboard:     dash,
		FechaHoy:      time.Now().Format("2006-01-02"),
		Traza:         traza,
		Alerta:        alerta,
		TipoAlerta:    tipoAlerta,
	}

	renderizarPlantilla(w, http.StatusOK, c.TmplDashboard, ctx)
}

// VerCategoria atiende GET /categoria/{slug} mostrando formulario de alta y tabla CRUD de esa categoría.
func (c *ActivoController) VerCategoria(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	slug := strings.TrimPrefix(r.URL.Path, "/categoria/")
	slug = strings.Trim(slug, "/")
	cat, existe := models.ObtenerCategoriaPorSlug(slug)
	if !existe {
		http.NotFound(w, r)
		return
	}

	activos, subtotal, sqlEjecutado, err := c.Model.ListarPorCategoria(cat.Nombre)
	if err != nil {
		http.Error(w, "Error al consultar activos de la categoría: "+err.Error(), http.StatusInternalServerError)
		return
	}

	flash := leerYLimpiarFlash(w, r)
	var traza TrazaMVC
	var alerta, tipoAlerta string

	if flash != nil {
		traza = flash.Traza
		alerta = flash.Alerta
		tipoAlerta = flash.TipoAlerta
	} else {
		traza = TrazaMVC{
			MetodoHTTP:     http.MethodGet,
			RutaHTTP:       cat.Ruta,
			Vista:          "views/layout.html + views/categoria.html",
			Controlador:    "ActivoController.VerCategoria()",
			Modelo:         fmt.Sprintf("ActivoModel.ListarPorCategoria(%q)", cat.Nombre),
			TransaccionSQL: sqlEjecutado,
			Timestamp:      time.Now().Format("02/01/2006 15:04:05"),
			EsTransaccion:  false,
		}
		registrarLogMVC(traza)
	}

	ctx := ContextoVista{
		TituloPagina:      cat.Nombre + " | Control de Activos Fijos MVC",
		PestanaActiva:     cat.Slug,
		CategoriasNav:     models.CatalogoCategorias,
		CategoriaActual:   cat,
		Activos:           activos,
		SubtotalCategoria: subtotal,
		FechaHoy:          time.Now().Format("2006-01-02"),
		Traza:             traza,
		Alerta:            alerta,
		TipoAlerta:        tipoAlerta,
	}

	renderizarPlantilla(w, http.StatusOK, c.TmplCategoria, ctx)
}

// CrearActivo atiende POST /activos/crear validando la entrada y ejecutando la transacción ACID en el Modelo.
func (c *ActivoController) CrearActivo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}

	slug := strings.TrimSpace(r.FormValue("categoria_slug"))
	cat, existe := models.ObtenerCategoriaPorSlug(slug)
	if !existe {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	activo, msgErr := validarCamposActivo(r, cat)
	if msgErr != "" {
		c.redirigirConErrorValidacion(w, r, cat.Ruta, r.URL.Path, "ActivoController.CrearActivo()", msgErr)
		return
	}

	nuevoID, sqlTx, err := c.Model.CrearActivo(activo)
	traza := TrazaMVC{
		MetodoHTTP:     http.MethodPost,
		RutaHTTP:       r.URL.Path,
		Vista:          "views/layout.html + views/categoria.html",
		Controlador:    "ActivoController.CrearActivo()",
		Modelo:         "ActivoModel.CrearActivo(activo)",
		TransaccionSQL: sqlTx,
		Timestamp:      time.Now().Format("02/01/2006 15:04:05"),
		EsTransaccion:  true,
	}

	if err != nil {
		traza.EsError = true
		registrarLogMVC(traza)
		guardarFlash(w, traza, "No se pudo registrar el activo (verifique que el código no esté duplicado): "+err.Error(), "error")
		http.Redirect(w, r, cat.Ruta, http.StatusSeeOther)
		return
	}

	registrarLogMVC(traza)
	guardarFlash(w, traza, fmt.Sprintf("Activo [%s] «%s» registrado exitosamente (ID #%d).", activo.Codigo, activo.Nombre, nuevoID), "exito")
	http.Redirect(w, r, cat.Ruta, http.StatusSeeOther)
}

// ActualizarActivo atiende POST /activos/actualizar validando los datos y ejecutando la transacción ACID de edición.
func (c *ActivoController) ActualizarActivo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}

	slug := strings.TrimSpace(r.FormValue("categoria_slug"))
	cat, existe := models.ObtenerCategoriaPorSlug(slug)
	if !existe {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	id, err := strconv.Atoi(strings.TrimSpace(r.FormValue("id")))
	if err != nil || id <= 0 {
		c.redirigirConErrorValidacion(w, r, cat.Ruta, r.URL.Path, "ActivoController.ActualizarActivo()", "El identificador del activo a editar no es válido.")
		return
	}

	activo, msgErr := validarCamposActivo(r, cat)
	if msgErr != "" {
		c.redirigirConErrorValidacion(w, r, cat.Ruta, r.URL.Path, "ActivoController.ActualizarActivo()", msgErr)
		return
	}
	activo.ID = id

	sqlTx, err := c.Model.ActualizarActivo(activo)
	traza := TrazaMVC{
		MetodoHTTP:     http.MethodPost,
		RutaHTTP:       r.URL.Path,
		Vista:          "views/layout.html + views/categoria.html",
		Controlador:    "ActivoController.ActualizarActivo()",
		Modelo:         fmt.Sprintf("ActivoModel.ActualizarActivo(id=%d)", id),
		TransaccionSQL: sqlTx,
		Timestamp:      time.Now().Format("02/01/2006 15:04:05"),
		EsTransaccion:  true,
	}

	if err != nil {
		traza.EsError = true
		registrarLogMVC(traza)
		guardarFlash(w, traza, "Error al actualizar el activo: "+err.Error(), "error")
		http.Redirect(w, r, cat.Ruta, http.StatusSeeOther)
		return
	}

	registrarLogMVC(traza)
	guardarFlash(w, traza, fmt.Sprintf("Activo [%s] «%s» actualizado correctamente.", activo.Codigo, activo.Nombre), "exito")
	http.Redirect(w, r, cat.Ruta, http.StatusSeeOther)
}

// EliminarActivo atiende POST /activos/eliminar ejecutando el borrado y su auditoría en transacción ACID.
func (c *ActivoController) EliminarActivo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}

	slug := strings.TrimSpace(r.FormValue("categoria_slug"))
	destino := "/"
	if cat, ok := models.ObtenerCategoriaPorSlug(slug); ok {
		destino = cat.Ruta
	}

	id, err := strconv.Atoi(strings.TrimSpace(r.FormValue("id")))
	if err != nil || id <= 0 {
		c.redirigirConErrorValidacion(w, r, destino, r.URL.Path, "ActivoController.EliminarActivo()", "Identificador de activo inválido para eliminación.")
		return
	}

	nombreCat, sqlTx, err := c.Model.EliminarActivo(id)
	if destino == "/" && nombreCat != "" {
		if cat, ok := models.ObtenerCategoriaPorNombre(nombreCat); ok {
			destino = cat.Ruta
		}
	}

	traza := TrazaMVC{
		MetodoHTTP:     http.MethodPost,
		RutaHTTP:       r.URL.Path,
		Vista:          "views/layout.html + views/categoria.html",
		Controlador:    "ActivoController.EliminarActivo()",
		Modelo:         fmt.Sprintf("ActivoModel.EliminarActivo(%d)", id),
		TransaccionSQL: sqlTx,
		Timestamp:      time.Now().Format("02/01/2006 15:04:05"),
		EsTransaccion:  true,
	}

	if err != nil {
		traza.EsError = true
		registrarLogMVC(traza)
		guardarFlash(w, traza, "Error al eliminar el activo: "+err.Error(), "error")
		http.Redirect(w, r, destino, http.StatusSeeOther)
		return
	}

	registrarLogMVC(traza)
	guardarFlash(w, traza, fmt.Sprintf("Activo #%d eliminado y registrado en auditoría.", id), "exito")
	http.Redirect(w, r, destino, http.StatusSeeOther)
}

// APIDashboard expone en JSON las métricas consolidadas del Dashboard y la bitácora de auditoría.
func (c *ActivoController) APIDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodGet {
		responderJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Método no permitido"})
		return
	}

	dash, sqlEjecutado, err := c.Model.ObtenerDashboard(20)
	if err != nil {
		responderJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	responderJSON(w, http.StatusOK, map[string]any{
		"dashboard": dash,
		"sql":       sqlEjecutado,
	})
}

// APIActivos expone en JSON todos los activos reales registrados en la base de datos.
func (c *ActivoController) APIActivos(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodGet {
		responderJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Método no permitido"})
		return
	}

	activos, sqlEjecutado, err := c.Model.ListarTodos()
	if err != nil {
		responderJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	responderJSON(w, http.StatusOK, map[string]any{
		"total":   len(activos),
		"activos": activos,
		"sql":     sqlEjecutado,
	})
}

func validarCamposActivo(r *http.Request, cat models.CategoriaSRI) (models.Activo, string) {
	codigo := strings.TrimSpace(r.FormValue("codigo"))
	nombre := strings.TrimSpace(r.FormValue("nombre"))
	observacion := strings.TrimSpace(r.FormValue("observacion"))
	rawCantidad := strings.TrimSpace(r.FormValue("cantidad"))
	rawUnitario := strings.TrimSpace(r.FormValue("valor_unitario"))
	rawFecha := strings.TrimSpace(r.FormValue("fecha_adquisicion"))

	if codigo == "" || len(codigo) > 60 {
		return models.Activo{}, "El Código es obligatorio y debe tener como máximo 60 caracteres."
	}
	if nombre == "" || len(nombre) > 180 {
		return models.Activo{}, "El Nombre / Descripción es obligatorio y debe tener como máximo 180 caracteres."
	}

	cantidad, err := strconv.Atoi(rawCantidad)
	if err != nil || cantidad <= 0 {
		return models.Activo{}, "La Cantidad debe ser un número entero mayor o igual a 1."
	}

	valorUnitario, err := strconv.ParseFloat(rawUnitario, 64)
	if err != nil || valorUnitario <= 0 {
		return models.Activo{}, "El Valor Unitario debe ser un monto numérico mayor a $0.00."
	}

	fechaAdq, err := time.Parse("2006-01-02", rawFecha)
	if err != nil {
		return models.Activo{}, "La Fecha de Adquisición no tiene un formato válido (YYYY-MM-DD)."
	}

	return models.Activo{
		Codigo:           codigo,
		Nombre:           nombre,
		Categoria:        cat.Nombre,
		Cantidad:         cantidad,
		ValorUnitario:    valorUnitario,
		VidaUtilAnios:    cat.VidaUtilAnios,
		FechaAdquisicion: fechaAdq,
		Observacion:      observacion,
	}, ""
}

func (c *ActivoController) redirigirConErrorValidacion(w http.ResponseWriter, r *http.Request, destino, rutaOrigen, metodoCtrl, msg string) {
	traza := TrazaMVC{
		MetodoHTTP:     http.MethodPost,
		RutaHTTP:       rutaOrigen,
		Vista:          "views/layout.html + views/categoria.html",
		Controlador:    metodoCtrl,
		Modelo:         "[Sin invocación al Modelo — Bloqueado en validación del Controlador]",
		TransaccionSQL: "-- Ninguna sentencia ni transacción SQL ejecutada",
		Timestamp:      time.Now().Format("02/01/2006 15:04:05"),
		EsTransaccion:  false,
		EsError:        true,
	}
	registrarLogMVC(traza)
	guardarFlash(w, traza, msg, "error")
	http.Redirect(w, r, destino, http.StatusSeeOther)
}

func guardarFlash(w http.ResponseWriter, traza TrazaMVC, alerta, tipo string) {
	if len(traza.TransaccionSQL) > 1800 {
		traza.TransaccionSQL = traza.TransaccionSQL[:1800] + "\n-- [traza resumida]"
	}
	payload, err := json.Marshal(flashCookie{
		Traza:      traza,
		Alerta:     alerta,
		TipoAlerta: tipo,
	})
	if err != nil {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     nombreCookieFlash,
		Value:    base64.RawURLEncoding.EncodeToString(payload),
		Path:     "/",
		MaxAge:   45,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func leerYLimpiarFlash(w http.ResponseWriter, r *http.Request) *flashCookie {
	ck, err := r.Cookie(nombreCookieFlash)
	if err != nil || ck.Value == "" {
		return nil
	}

	http.SetCookie(w, &http.Cookie{
		Name:     nombreCookieFlash,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	raw, err := base64.RawURLEncoding.DecodeString(ck.Value)
	if err != nil {
		return nil
	}
	var fc flashCookie
	if err := json.Unmarshal(raw, &fc); err != nil {
		return nil
	}
	return &fc
}

func registrarLogMVC(t TrazaMVC) {
	log.Printf("[MVC] %s %s | Vista: %s | Ctrl: %s | Modelo: %s",
		t.MetodoHTTP, t.RutaHTTP, t.Vista, t.Controlador, t.Modelo)
}

func renderizarPlantilla(w http.ResponseWriter, status int, tmpl *template.Template, ctx ContextoVista) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := tmpl.ExecuteTemplate(w, "layout.html", ctx); err != nil {
		log.Printf("[ERROR VISTA] Fallo al renderizar plantilla: %v", err)
	}
}

func responderJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func formatearMoneda(v float64) string {
	negativo := v < 0
	if negativo {
		v = -v
	}
	partes := strings.Split(fmt.Sprintf("%.2f", v), ".")
	entero := partes[0]
	var sb strings.Builder
	for i, c := range entero {
		if i > 0 && (len(entero)-i)%3 == 0 {
			sb.WriteByte(',')
		}
		sb.WriteRune(c)
	}
	if negativo {
		return "-$" + sb.String() + "." + partes[1]
	}
	return "$" + sb.String() + "." + partes[1]
}
