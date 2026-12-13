package models

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"
)

// CategoriasPermitidas define el catálogo oficial de categorías de Activos Fijos según NIC 16.
var CategoriasPermitidas = []string{
	"Edificaciones e Instalaciones",
	"Maquinaria y Equipo",
	"Muebles y Enseres",
	"Equipos de Computación",
	"Vehículos",
}

// EstadosPermitidos define los estados operativos válidos de un activo fijo.
var EstadosPermitidos = []string{
	"Operativo",
	"En Mantenimiento",
	"Dañado",
	"Dado de Baja",
}

// Activo representa la entidad de dominio de un Activo Fijo y sus métricas contables NIC 16.
type Activo struct {
	ID                    int       `json:"id"`
	CodigoQR              string    `json:"codigo_qr"`
	Nombre                string    `json:"nombre"`
	Categoria             string    `json:"categoria"`
	Estado                string    `json:"estado"`
	CostoInicial          float64   `json:"costo_inicial"`
	ValorResidual         float64   `json:"valor_residual"`
	VidaUtilAnios         int       `json:"vida_util_anios"`
	MesesUso              int       `json:"meses_uso"`
	Reparaciones          int       `json:"reparaciones"`
	Custodio              string    `json:"custodio"`
	CreadoEn              time.Time `json:"creado_en"`
	ImporteDepreciable    float64   `json:"importe_depreciable"`
	DepreciacionMensual   float64   `json:"depreciacion_mensual"`
	DepreciacionAcumulada float64   `json:"depreciacion_acumulada"`
	ValorNetoLibros       float64   `json:"valor_neto_libros"`
	PorcentajeDepreciado  float64   `json:"porcentaje_depreciado"`
}

// DistribucionItem representa una fila de agrupación estadística para barras de distribución.
type DistribucionItem struct {
	Etiqueta   string  `json:"etiqueta"`
	Cantidad   int     `json:"cantidad"`
	Porcentaje float64 `json:"porcentaje"`
	MontoTotal float64 `json:"monto_total"`
}

// DashboardStats concentra los indicadores ejecutivos consolidados del inventario de activos.
type DashboardStats struct {
	TotalActivos          int                `json:"total_activos"`
	InversionTotal        float64            `json:"inversion_total"`
	DepreciacionAcumulada float64            `json:"depreciacion_acumulada"`
	ValorNetoLibros       float64            `json:"valor_neto_libros"`
	TotalReparaciones     int                `json:"total_reparaciones"`
	PorCategoria          []DistribucionItem `json:"por_categoria"`
	PorEstado             []DistribucionItem `json:"por_estado"`
}

// CalcularDepreciacionNIC16 aplica el método lineal de la norma contable NIC 16:
// ((costo_inicial - valor_residual) / (vida_util_anios * 12)) * meses_uso
// garantizando que la depreciación acumulada nunca exceda el importe depreciable.
func (a *Activo) CalcularDepreciacionNIC16() {
	importeDepreciable := a.CostoInicial - a.ValorResidual
	if importeDepreciable < 0 {
		importeDepreciable = 0
	}

	var depMensual, depAcumulada float64
	mesesVidaUtil := a.VidaUtilAnios * 12
	if mesesVidaUtil > 0 && importeDepreciable > 0 {
		depMensual = importeDepreciable / float64(mesesVidaUtil)
		if a.MesesUso > 0 {
			depAcumulada = depMensual * float64(a.MesesUso)
		}
		if depAcumulada > importeDepreciable {
			depAcumulada = importeDepreciable
		}
	}

	valorNeto := a.CostoInicial - depAcumulada
	var porcentaje float64
	if importeDepreciable > 0 {
		porcentaje = (depAcumulada / importeDepreciable) * 100
		if porcentaje > 100 {
			porcentaje = 100
		}
	}

	a.ImporteDepreciable = redondearMoneda(importeDepreciable)
	a.DepreciacionMensual = redondearMoneda(depMensual)
	a.DepreciacionAcumulada = redondearMoneda(depAcumulada)
	a.ValorNetoLibros = redondearMoneda(valorNeto)
	a.PorcentajeDepreciado = redondearMoneda(porcentaje)
}

func redondearMoneda(valor float64) float64 {
	return math.Round(valor*100) / 100
}

// ActivoModel encapsula el acceso exclusivo a datos en PostgreSQL para la capa Modelo.
type ActivoModel struct {
	DB *sql.DB
}

// NewActivoModel construye una nueva instancia de la capa Modelo inyectando la conexión SQL.
func NewActivoModel(db *sql.DB) *ActivoModel {
	return &ActivoModel{DB: db}
}

// ListarActivos recupera todos los activos fijos ordenados por ID descendente y calcula su depreciación NIC 16.
func (m *ActivoModel) ListarActivos() ([]Activo, string, error) {
	query := `SELECT id, codigo_qr, nombre, categoria, estado, costo_inicial, valor_residual, vida_util_anios, meses_uso, reparaciones, custodio, creado_en FROM activos ORDER BY id DESC;`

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
			&a.CodigoQR,
			&a.Nombre,
			&a.Categoria,
			&a.Estado,
			&a.CostoInicial,
			&a.ValorResidual,
			&a.VidaUtilAnios,
			&a.MesesUso,
			&a.Reparaciones,
			&a.Custodio,
			&a.CreadoEn,
		); err != nil {
			return nil, query, err
		}
		a.CalcularDepreciacionNIC16()
		activos = append(activos, a)
	}

	if err := rows.Err(); err != nil {
		return nil, query, err
	}

	return activos, query, nil
}

// ObtenerEstadisticasDashboard consulta los activos en PostgreSQL y consolida KPIs financieros, NIC 16 y distribuciones.
func (m *ActivoModel) ObtenerEstadisticasDashboard() (DashboardStats, string, error) {
	query := `SELECT categoria, estado, costo_inicial, valor_residual, vida_util_anios, meses_uso, reparaciones FROM activos;`

	rows, err := m.DB.Query(query)
	if err != nil {
		return DashboardStats{}, query, err
	}
	defer rows.Close()

	var stats DashboardStats
	conteoCat := make(map[string]int)
	montoCat := make(map[string]float64)
	conteoEst := make(map[string]int)
	montoEst := make(map[string]float64)

	for rows.Next() {
		var a Activo
		if err := rows.Scan(
			&a.Categoria,
			&a.Estado,
			&a.CostoInicial,
			&a.ValorResidual,
			&a.VidaUtilAnios,
			&a.MesesUso,
			&a.Reparaciones,
		); err != nil {
			return DashboardStats{}, query, err
		}

		a.CalcularDepreciacionNIC16()

		stats.TotalActivos++
		stats.InversionTotal += a.CostoInicial
		stats.DepreciacionAcumulada += a.DepreciacionAcumulada
		stats.ValorNetoLibros += a.ValorNetoLibros
		stats.TotalReparaciones += a.Reparaciones

		conteoCat[a.Categoria]++
		montoCat[a.Categoria] += a.CostoInicial
		conteoEst[a.Estado]++
		montoEst[a.Estado] += a.ValorNetoLibros
	}

	if err := rows.Err(); err != nil {
		return DashboardStats{}, query, err
	}

	stats.InversionTotal = redondearMoneda(stats.InversionTotal)
	stats.DepreciacionAcumulada = redondearMoneda(stats.DepreciacionAcumulada)
	stats.ValorNetoLibros = redondearMoneda(stats.ValorNetoLibros)

	stats.PorCategoria = make([]DistribucionItem, 0, len(CategoriasPermitidas))
	for _, cat := range CategoriasPermitidas {
		cant := conteoCat[cat]
		var pct float64
		if stats.TotalActivos > 0 {
			pct = redondearMoneda((float64(cant) / float64(stats.TotalActivos)) * 100)
		}
		stats.PorCategoria = append(stats.PorCategoria, DistribucionItem{
			Etiqueta:   cat,
			Cantidad:   cant,
			Porcentaje: pct,
			MontoTotal: redondearMoneda(montoCat[cat]),
		})
	}

	stats.PorEstado = make([]DistribucionItem, 0, len(EstadosPermitidos))
	for _, est := range EstadosPermitidos {
		cant := conteoEst[est]
		var pct float64
		if stats.TotalActivos > 0 {
			pct = redondearMoneda((float64(cant) / float64(stats.TotalActivos)) * 100)
		}
		stats.PorEstado = append(stats.PorEstado, DistribucionItem{
			Etiqueta:   est,
			Cantidad:   cant,
			Porcentaje: pct,
			MontoTotal: redondearMoneda(montoEst[est]),
		})
	}

	return stats, query, nil
}

// CrearActivo inserta un nuevo registro de activo fijo en PostgreSQL y retorna la sentencia SQL ejecutada.
func (m *ActivoModel) CrearActivo(a Activo) (string, error) {
	query := `INSERT INTO activos (codigo_qr, nombre, categoria, estado, costo_inicial, valor_residual, vida_util_anios, meses_uso, reparaciones, custodio) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id;`
	sqlTrace := fmt.Sprintf("%s -- [params: codigo_qr=%q, nombre=%q, categoria=%q, estado=%q, costo=%.2f, residual=%.2f, vida_anios=%d, meses=%d]",
		query, a.CodigoQR, a.Nombre, a.Categoria, a.Estado, a.CostoInicial, a.ValorResidual, a.VidaUtilAnios, a.MesesUso)

	var nuevoID int
	err := m.DB.QueryRow(
		query,
		a.CodigoQR,
		a.Nombre,
		a.Categoria,
		a.Estado,
		a.CostoInicial,
		a.ValorResidual,
		a.VidaUtilAnios,
		a.MesesUso,
		a.Reparaciones,
		a.Custodio,
	).Scan(&nuevoID)
	if err != nil {
		return sqlTrace, err
	}

	return sqlTrace, nil
}

// RegistrarReparacion incrementa atómicamente en +1 el contador de reparaciones del activo indicado.
func (m *ActivoModel) RegistrarReparacion(id int) (string, error) {
	query := `UPDATE activos SET reparaciones = reparaciones + 1 WHERE id = $1;`
	sqlTrace := fmt.Sprintf("%s -- [params: $1=%d]", query, id)

	res, err := m.DB.Exec(query, id)
	if err != nil {
		return sqlTrace, err
	}

	filas, err := res.RowsAffected()
	if err != nil {
		return sqlTrace, err
	}
	if filas == 0 {
		return sqlTrace, errors.New("activo no encontrado para registrar reparación")
	}

	return sqlTrace, nil
}

// CambiarEstado actualiza el estado operativo de un activo fijo en PostgreSQL.
func (m *ActivoModel) CambiarEstado(id int, estado string) (string, error) {
	query := `UPDATE activos SET estado = $1 WHERE id = $2;`
	sqlTrace := fmt.Sprintf("%s -- [params: $1=%q, $2=%d]", query, estado, id)

	res, err := m.DB.Exec(query, estado, id)
	if err != nil {
		return sqlTrace, err
	}

	filas, err := res.RowsAffected()
	if err != nil {
		return sqlTrace, err
	}
	if filas == 0 {
		return sqlTrace, errors.New("activo no encontrado para actualización de estado")
	}

	return sqlTrace, nil
}
