package models

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"
)

// CategoriaSRI define la configuración contable y tributaria (SRI Ecuador) de cada categoría de activo fijo.
type CategoriaSRI struct {
	Slug          string  `json:"slug"`
	Nombre        string  `json:"nombre"`
	Ruta          string  `json:"ruta"`
	VidaUtilAnios int     `json:"vida_util_anios"`
	TasaAnualPct  float64 `json:"tasa_anual_pct"`
	ReferenciaSRI string  `json:"referencia_sri"`
}

// CatalogoCategorias define las 6 categorías oficiales con su vida útil referencial SRI.
var CatalogoCategorias = []CategoriaSRI{
	{
		Slug:          "terrenos",
		Nombre:        "Terrenos",
		Ruta:          "/categoria/terrenos",
		VidaUtilAnios: 0,
		TasaAnualPct:  0,
		ReferenciaSRI: "No depreciable (0 años — Bien raíz sin desgaste contable)",
	},
	{
		Slug:          "edificios",
		Nombre:        "Edificios",
		Ruta:          "/categoria/edificios",
		VidaUtilAnios: 20,
		TasaAnualPct:  5.00,
		ReferenciaSRI: "Vida útil referencial SRI: 20 años / 5.00% anual",
	},
	{
		Slug:          "maquinaria",
		Nombre:        "Maquinaria y Equipos",
		Ruta:          "/categoria/maquinaria",
		VidaUtilAnios: 10,
		TasaAnualPct:  10.00,
		ReferenciaSRI: "Vida útil referencial SRI: 10 años / 10.00% anual",
	},
	{
		Slug:          "muebles",
		Nombre:        "Muebles y Enseres",
		Ruta:          "/categoria/muebles",
		VidaUtilAnios: 10,
		TasaAnualPct:  10.00,
		ReferenciaSRI: "Vida útil referencial SRI: 10 años / 10.00% anual",
	},
	{
		Slug:          "computacion",
		Nombre:        "Computación",
		Ruta:          "/categoria/computacion",
		VidaUtilAnios: 3,
		TasaAnualPct:  33.33,
		ReferenciaSRI: "Vida útil referencial SRI: 3 años / 33.33% anual",
	},
	{
		Slug:          "vehiculos",
		Nombre:        "Vehículos",
		Ruta:          "/categoria/vehiculos",
		VidaUtilAnios: 5,
		TasaAnualPct:  20.00,
		ReferenciaSRI: "Vida útil referencial SRI: 5 años / 20.00% anual",
	},
}

// ObtenerCategoriaPorSlug busca una categoría oficial a partir de su identificador de ruta (slug).
func ObtenerCategoriaPorSlug(slug string) (CategoriaSRI, bool) {
	for _, cat := range CatalogoCategorias {
		if cat.Slug == slug {
			return cat, true
		}
	}
	return CategoriaSRI{}, false
}

// ObtenerCategoriaPorNombre busca una categoría oficial a partir de su nombre exacto.
func ObtenerCategoriaPorNombre(nombre string) (CategoriaSRI, bool) {
	for _, cat := range CatalogoCategorias {
		if cat.Nombre == nombre {
			return cat, true
		}
	}
	return CategoriaSRI{}, false
}

// Activo representa un registro en la tabla `activos` de PostgreSQL.
type Activo struct {
	ID               int       `json:"id"`
	Codigo           string    `json:"codigo"`
	Nombre           string    `json:"nombre"`
	Categoria        string    `json:"categoria"`
	Cantidad         int       `json:"cantidad"`
	ValorUnitario    float64   `json:"valor_unitario"`
	ValorTotal       float64   `json:"valor_total"`
	VidaUtilAnios    int       `json:"vida_util_anios"`
	FechaAdquisicion time.Time `json:"fecha_adquisicion"`
	Observacion      string    `json:"observacion"`
	CreadoEn         time.Time `json:"creado_en"`
}

// FechaISO devuelve la fecha de adquisición en formato YYYY-MM-DD para controles HTML input[type="date"].
func (a Activo) FechaISO() string {
	if a.FechaAdquisicion.IsZero() {
		return ""
	}
	return a.FechaAdquisicion.Format("2006-01-02")
}

// MovimientoAuditoria representa un registro inmutable en la tabla `auditoria_movimientos`.
type MovimientoAuditoria struct {
	ID            int       `json:"id"`
	ActivoID      *int      `json:"activo_id"`
	Accion        string    `json:"accion"`
	Categoria     string    `json:"categoria"`
	Detalle       string    `json:"detalle"`
	MontoAfectado float64   `json:"monto_afectado"`
	Fecha         time.Time `json:"fecha"`
}

// ResumenCategoria concentra los valores acumulados de una categoría para el gráfico del Dashboard.
type ResumenCategoria struct {
	Slug          string  `json:"slug"`
	Nombre        string  `json:"nombre"`
	Ruta          string  `json:"ruta"`
	TotalActivos  int     `json:"total_activos"`
	MontoTotal    float64 `json:"monto_total"`
	Porcentaje    float64 `json:"porcentaje"`
	VidaUtilAnios int     `json:"vida_util_anios"`
}

// DashboardData agrupa los KPIs ejecutivos, la distribución por categoría y los últimos movimientos de auditoría.
type DashboardData struct {
	TotalActivos            int                   `json:"total_activos"`
	TotalUnidades           int                   `json:"total_unidades"`
	InversionTotal          float64               `json:"inversion_total"`
	CategoriaMayorInversion string                `json:"categoria_mayor_inversion"`
	MontoMayorInversion     float64               `json:"monto_mayor_inversion"`
	PorCategoria            []ResumenCategoria    `json:"por_categoria"`
	UltimosMovimientos      []MovimientoAuditoria `json:"ultimos_movimientos"`
}

func redondearMoneda(v float64) float64 {
	return math.Round(v*100) / 100
}

// PrepararValoresContables calcula `valor_total = cantidad * valor_unitario` y asigna la vida útil SRI según la categoría.
func (a *Activo) PrepararValoresContables() error {
	cat, ok := ObtenerCategoriaPorNombre(a.Categoria)
	if !ok {
		return fmt.Errorf("categoría %q no válida", a.Categoria)
	}
	a.VidaUtilAnios = cat.VidaUtilAnios
	a.ValorUnitario = redondearMoneda(a.ValorUnitario)
	a.ValorTotal = redondearMoneda(float64(a.Cantidad) * a.ValorUnitario)
	return nil
}

// ActivoModel encapsula el acceso a PostgreSQL y la ejecución de transacciones ACID.
type ActivoModel struct {
	DB *sql.DB
}

// NewActivoModel crea una nueva instancia de la capa Modelo.
func NewActivoModel(db *sql.DB) *ActivoModel {
	return &ActivoModel{DB: db}
}

// ListarPorCategoria obtiene todos los activos pertenecientes a una categoría específica y calcula su subtotal.
func (m *ActivoModel) ListarPorCategoria(nombreCategoria string) ([]Activo, float64, string, error) {
	query := `SELECT id, codigo, nombre, categoria, cantidad, valor_unitario, valor_total, vida_util_anios, fecha_adquisicion, observacion, creado_en
FROM activos
WHERE categoria = $1
ORDER BY fecha_adquisicion DESC, id DESC;`

	sqlTrace := fmt.Sprintf("-- Consulta de lectura parametrizada\nSELECT id, codigo, nombre, categoria, cantidad, valor_unitario, valor_total, vida_util_anios, fecha_adquisicion, observacion, creado_en\nFROM activos\nWHERE categoria = %q\nORDER BY fecha_adquisicion DESC, id DESC;", nombreCategoria)

	rows, err := m.DB.Query(query, nombreCategoria)
	if err != nil {
		return nil, 0, sqlTrace, err
	}
	defer rows.Close()

	activos := make([]Activo, 0)
	var subtotal float64

	for rows.Next() {
		var a Activo
		if err := rows.Scan(
			&a.ID,
			&a.Codigo,
			&a.Nombre,
			&a.Categoria,
			&a.Cantidad,
			&a.ValorUnitario,
			&a.ValorTotal,
			&a.VidaUtilAnios,
			&a.FechaAdquisicion,
			&a.Observacion,
			&a.CreadoEn,
		); err != nil {
			return nil, 0, sqlTrace, err
		}
		subtotal += a.ValorTotal
		activos = append(activos, a)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, sqlTrace, err
	}

	return activos, redondearMoneda(subtotal), sqlTrace, nil
}

// ListarTodos obtiene el inventario completo de activos fijos (útil para exportación o endpoint JSON).
func (m *ActivoModel) ListarTodos() ([]Activo, string, error) {
	query := `SELECT id, codigo, nombre, categoria, cantidad, valor_unitario, valor_total, vida_util_anios, fecha_adquisicion, observacion, creado_en
FROM activos
ORDER BY id DESC;`

	rows, err := m.DB.Query(query)
	if err != nil {
		return nil, query, err
	}
	defer rows.Close()

	activos := make([]Activo, 0)
	for rows.Next() {
		var a Activo
		if err := rows.Scan(
			&a.ID,
			&a.Codigo,
			&a.Nombre,
			&a.Categoria,
			&a.Cantidad,
			&a.ValorUnitario,
			&a.ValorTotal,
			&a.VidaUtilAnios,
			&a.FechaAdquisicion,
			&a.Observacion,
			&a.CreadoEn,
		); err != nil {
			return nil, query, err
		}
		activos = append(activos, a)
	}

	if err := rows.Err(); err != nil {
		return nil, query, err
	}

	return activos, query, nil
}

// ObtenerDashboard consolida KPIs globales, distribución en las 6 categorías y los últimos movimientos de auditoría.
func (m *ActivoModel) ObtenerDashboard(limiteMovimientos int) (DashboardData, string, error) {
	if limiteMovimientos <= 0 {
		limiteMovimientos = 12
	}

	queryResumen := `SELECT categoria, COUNT(*), COALESCE(SUM(cantidad), 0), COALESCE(SUM(valor_total), 0)
FROM activos
GROUP BY categoria;`

	queryAuditoria := `SELECT id, activo_id, accion, categoria, detalle, monto_afectado, fecha
FROM auditoria_movimientos
ORDER BY fecha DESC, id DESC
LIMIT $1;`

	sqlTrace := fmt.Sprintf("%s\n\n%s -- [$1 = %d]", queryResumen, queryAuditoria, limiteMovimientos)

	rows, err := m.DB.Query(queryResumen)
	if err != nil {
		return DashboardData{}, sqlTrace, err
	}
	defer rows.Close()

	type aggr struct {
		registros int
		unidades  int
		monto     float64
	}
	mapaCat := make(map[string]aggr)

	var data DashboardData
	for rows.Next() {
		var cat string
		var reg, unid int
		var monto float64
		if err := rows.Scan(&cat, &reg, &unid, &monto); err != nil {
			return DashboardData{}, sqlTrace, err
		}
		mapaCat[cat] = aggr{registros: reg, unidades: unid, monto: redondearMoneda(monto)}
		data.TotalActivos += reg
		data.TotalUnidades += unid
		data.InversionTotal += monto
	}
	if err := rows.Err(); err != nil {
		return DashboardData{}, sqlTrace, err
	}
	data.InversionTotal = redondearMoneda(data.InversionTotal)

	data.PorCategoria = make([]ResumenCategoria, 0, len(CatalogoCategorias))
	var maxMonto float64
	var mejorCategoria string

	for _, cat := range CatalogoCategorias {
		item := mapaCat[cat.Nombre]
		var pct float64
		if data.InversionTotal > 0 && item.monto > 0 {
			pct = redondearMoneda((item.monto / data.InversionTotal) * 100)
		}
		if item.monto > maxMonto {
			maxMonto = item.monto
			mejorCategoria = cat.Nombre
		}
		data.PorCategoria = append(data.PorCategoria, ResumenCategoria{
			Slug:          cat.Slug,
			Nombre:        cat.Nombre,
			Ruta:          cat.Ruta,
			TotalActivos:  item.registros,
			MontoTotal:    item.monto,
			Porcentaje:    pct,
			VidaUtilAnios: cat.VidaUtilAnios,
		})
	}

	if mejorCategoria == "" || maxMonto <= 0 {
		data.CategoriaMayorInversion = "Sin registros"
		data.MontoMayorInversion = 0
	} else {
		data.CategoriaMayorInversion = mejorCategoria
		data.MontoMayorInversion = maxMonto
	}

	auditRows, err := m.DB.Query(queryAuditoria, limiteMovimientos)
	if err != nil {
		return DashboardData{}, sqlTrace, err
	}
	defer auditRows.Close()

	data.UltimosMovimientos = make([]MovimientoAuditoria, 0)
	for auditRows.Next() {
		var mov MovimientoAuditoria
		var activoID sql.NullInt64
		if err := auditRows.Scan(
			&mov.ID,
			&activoID,
			&mov.Accion,
			&mov.Categoria,
			&mov.Detalle,
			&mov.MontoAfectado,
			&mov.Fecha,
		); err != nil {
			return DashboardData{}, sqlTrace, err
		}
		if activoID.Valid {
			val := int(activoID.Int64)
			mov.ActivoID = &val
		}
		data.UltimosMovimientos = append(data.UltimosMovimientos, mov)
	}
	if err := auditRows.Err(); err != nil {
		return DashboardData{}, sqlTrace, err
	}

	return data, sqlTrace, nil
}

// CrearActivo inserta un activo fijo y registra su auditoría dentro de una transacción ACID real.
func (m *ActivoModel) CrearActivo(a Activo) (int, string, error) {
	if err := a.PrepararValoresContables(); err != nil {
		return 0, "", err
	}

	tx, err := m.DB.Begin()
	if err != nil {
		return 0, "BEGIN; -- Error al iniciar transacción", err
	}
	defer tx.Rollback()

	insertActivoSQL := `INSERT INTO activos (codigo, nombre, categoria, cantidad, valor_unitario, valor_total, vida_util_anios, fecha_adquisicion, observacion)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id;`

	var nuevoID int
	err = tx.QueryRow(
		insertActivoSQL,
		a.Codigo,
		a.Nombre,
		a.Categoria,
		a.Cantidad,
		a.ValorUnitario,
		a.ValorTotal,
		a.VidaUtilAnios,
		a.FechaAdquisicion,
		a.Observacion,
	).Scan(&nuevoID)
	if err != nil {
		traceErr := fmt.Sprintf("BEGIN;\nINSERT INTO activos (codigo, nombre, categoria, cantidad, valor_unitario, valor_total, vida_util_anios, fecha_adquisicion, observacion)\nVALUES (%q, %q, %q, %d, %.2f, %.2f, %d, '%s', %q);\nROLLBACK; -- Error: %v",
			a.Codigo, a.Nombre, a.Categoria, a.Cantidad, a.ValorUnitario, a.ValorTotal, a.VidaUtilAnios, a.FechaISO(), a.Observacion, err)
		return 0, traceErr, err
	}

	detalle := fmt.Sprintf("Alta de activo [%s] %s (%d u. x $%.2f)", a.Codigo, a.Nombre, a.Cantidad, a.ValorUnitario)
	insertAuditSQL := `INSERT INTO auditoria_movimientos (activo_id, accion, categoria, detalle, monto_afectado, fecha)
VALUES ($1, 'CREAR', $2, $3, $4, NOW());`

	if _, err := tx.Exec(insertAuditSQL, nuevoID, a.Categoria, detalle, a.ValorTotal); err != nil {
		traceErr := fmt.Sprintf("BEGIN;\nINSERT INTO activos ... RETURNING id=%d;\nINSERT INTO auditoria_movimientos ...;\nROLLBACK; -- Error en auditoría: %v", nuevoID, err)
		return 0, traceErr, err
	}

	if err := tx.Commit(); err != nil {
		return 0, "BEGIN; ... ROLLBACK; -- Error al confirmar COMMIT", err
	}

	sqlTrace := fmt.Sprintf(
		"BEGIN;\nINSERT INTO activos (codigo, nombre, categoria, cantidad, valor_unitario, valor_total, vida_util_anios, fecha_adquisicion, observacion)\nVALUES (%q, %q, %q, %d, %.2f, %.2f, %d, '%s', %q) RETURNING id; -- [id=%d]\nINSERT INTO auditoria_movimientos (activo_id, accion, categoria, detalle, monto_afectado, fecha)\nVALUES (%d, 'CREAR', %q, %q, %.2f, NOW());\nCOMMIT;",
		a.Codigo, a.Nombre, a.Categoria, a.Cantidad, a.ValorUnitario, a.ValorTotal, a.VidaUtilAnios, a.FechaISO(), a.Observacion, nuevoID,
		nuevoID, a.Categoria, detalle, a.ValorTotal,
	)

	return nuevoID, sqlTrace, nil
}

// ActualizarActivo modifica un activo existente y registra la auditoría ('EDITAR') dentro de una transacción ACID real.
func (m *ActivoModel) ActualizarActivo(a Activo) (string, error) {
	if err := a.PrepararValoresContables(); err != nil {
		return "", err
	}

	tx, err := m.DB.Begin()
	if err != nil {
		return "BEGIN; -- Error al iniciar transacción", err
	}
	defer tx.Rollback()

	var codigoAnterior, nombreAnterior string
	var montoAnterior float64
	err = tx.QueryRow(`SELECT codigo, nombre, valor_total FROM activos WHERE id = $1 FOR UPDATE;`, a.ID).
		Scan(&codigoAnterior, &nombreAnterior, &montoAnterior)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Sprintf("BEGIN;\nSELECT ... FROM activos WHERE id = %d FOR UPDATE;\nROLLBACK; -- Activo no encontrado", a.ID), errors.New("el activo solicitado no existe")
		}
		return "BEGIN;\nROLLBACK;", err
	}

	updateSQL := `UPDATE activos
SET codigo = $1, nombre = $2, categoria = $3, cantidad = $4, valor_unitario = $5, valor_total = $6, vida_util_anios = $7, fecha_adquisicion = $8, observacion = $9
WHERE id = $10;`

	res, err := tx.Exec(
		updateSQL,
		a.Codigo,
		a.Nombre,
		a.Categoria,
		a.Cantidad,
		a.ValorUnitario,
		a.ValorTotal,
		a.VidaUtilAnios,
		a.FechaAdquisicion,
		a.Observacion,
		a.ID,
	)
	if err != nil {
		traceErr := fmt.Sprintf("BEGIN;\nUPDATE activos SET codigo=%q, nombre=%q, cantidad=%d, valor_unitario=%.2f, valor_total=%.2f WHERE id=%d;\nROLLBACK; -- Error: %v",
			a.Codigo, a.Nombre, a.Cantidad, a.ValorUnitario, a.ValorTotal, a.ID, err)
		return traceErr, err
	}

	filas, err := res.RowsAffected()
	if err != nil || filas == 0 {
		return fmt.Sprintf("BEGIN;\nUPDATE activos WHERE id = %d;\nROLLBACK;", a.ID), errors.New("no se pudo actualizar el activo")
	}

	detalle := fmt.Sprintf("Edición de activo [%s] %s (%d u. x $%.2f; anterior: $%.2f)",
		a.Codigo, a.Nombre, a.Cantidad, a.ValorUnitario, montoAnterior)

	insertAuditSQL := `INSERT INTO auditoria_movimientos (activo_id, accion, categoria, detalle, monto_afectado, fecha)
VALUES ($1, 'EDITAR', $2, $3, $4, NOW());`

	if _, err := tx.Exec(insertAuditSQL, a.ID, a.Categoria, detalle, a.ValorTotal); err != nil {
		return fmt.Sprintf("BEGIN;\nUPDATE activos WHERE id=%d;\nROLLBACK; -- Error en auditoría: %v", a.ID, err), err
	}

	if err := tx.Commit(); err != nil {
		return "BEGIN; ... ROLLBACK; -- Error al confirmar COMMIT", err
	}

	sqlTrace := fmt.Sprintf(
		"BEGIN;\nUPDATE activos SET codigo=%q, nombre=%q, categoria=%q, cantidad=%d, valor_unitario=%.2f, valor_total=%.2f, vida_util_anios=%d, fecha_adquisicion='%s', observacion=%q WHERE id=%d;\nINSERT INTO auditoria_movimientos (activo_id, accion, categoria, detalle, monto_afectado, fecha)\nVALUES (%d, 'EDITAR', %q, %q, %.2f, NOW());\nCOMMIT;",
		a.Codigo, a.Nombre, a.Categoria, a.Cantidad, a.ValorUnitario, a.ValorTotal, a.VidaUtilAnios, a.FechaISO(), a.Observacion, a.ID,
		a.ID, a.Categoria, detalle, a.ValorTotal,
	)

	return sqlTrace, nil
}

// EliminarActivo borra un activo fijo y registra el movimiento ('ELIMINAR') dentro de una transacción ACID real.
func (m *ActivoModel) EliminarActivo(id int) (string, string, error) {
	tx, err := m.DB.Begin()
	if err != nil {
		return "", "BEGIN; -- Error al iniciar transacción", err
	}
	defer tx.Rollback()

	var codigo, nombre, categoria string
	var valorTotal float64
	err = tx.QueryRow(`SELECT codigo, nombre, categoria, valor_total FROM activos WHERE id = $1 FOR UPDATE;`, id).
		Scan(&codigo, &nombre, &categoria, &valorTotal)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Sprintf("BEGIN;\nSELECT codigo, nombre, categoria, valor_total FROM activos WHERE id = %d FOR UPDATE;\nROLLBACK; -- No existe", id), errors.New("el activo ya no existe")
		}
		return "", "BEGIN;\nROLLBACK;", err
	}

	res, err := tx.Exec(`DELETE FROM activos WHERE id = $1;`, id)
	if err != nil {
		return categoria, fmt.Sprintf("BEGIN;\nDELETE FROM activos WHERE id = %d;\nROLLBACK; -- Error: %v", id, err), err
	}
	if filas, _ := res.RowsAffected(); filas == 0 {
		return categoria, fmt.Sprintf("BEGIN;\nDELETE FROM activos WHERE id = %d;\nROLLBACK;", id), errors.New("no se eliminó ningún registro")
	}

	detalle := fmt.Sprintf("Baja/eliminación de activo [%s] %s", codigo, nombre)
	insertAuditSQL := `INSERT INTO auditoria_movimientos (activo_id, accion, categoria, detalle, monto_afectado, fecha)
VALUES ($1, 'ELIMINAR', $2, $3, $4, NOW());`

	if _, err := tx.Exec(insertAuditSQL, id, categoria, detalle, valorTotal); err != nil {
		return categoria, fmt.Sprintf("BEGIN;\nDELETE FROM activos WHERE id = %d;\nROLLBACK; -- Error en auditoría: %v", id, err), err
	}

	if err := tx.Commit(); err != nil {
		return categoria, "BEGIN; ... ROLLBACK; -- Error al confirmar COMMIT", err
	}

	sqlTrace := fmt.Sprintf(
		"BEGIN;\nDELETE FROM activos WHERE id = %d;\nINSERT INTO auditoria_movimientos (activo_id, accion, categoria, detalle, monto_afectado, fecha)\nVALUES (%d, 'ELIMINAR', %q, %q, %.2f, NOW());\nCOMMIT;",
		id, id, categoria, detalle, valorTotal,
	)

	return categoria, sqlTrace, nil
}
