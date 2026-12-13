package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/wels-soft/mvc/controllers"
	"github.com/wels-soft/mvc/models"
)

func main() {
	// 1. Carga de variables de entorno desde archivo .env (si existe)
	if err := godotenv.Load(); err != nil {
		log.Println("[INFO] Archivo .env no detectado; se utilizarán variables de entorno del sistema.")
	}

	dbHost := obtenerEnv("DB_HOST", "localhost")
	dbPort := obtenerEnv("DB_PORT", "5432")
	dbUser := obtenerEnv("DB_USER", "postgres")
	dbPass := obtenerEnv("DB_PASS", "")
	dbName := obtenerEnv("DB_NAME", "activos_mvc")
	dbSSLMode := obtenerEnv("DB_SSLMODE", "disable")
	appPort := obtenerEnv("APP_PORT", "8085")

	// 2. Conexión a PostgreSQL mediante github.com/lib/pq
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		dbHost, dbPort, dbUser, dbPass, dbName, dbSSLMode,
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("[FATAL] Error al configurar el driver PostgreSQL: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("[FATAL] No se pudo establecer conexión con PostgreSQL (%s:%s/%s): %v", dbHost, dbPort, dbName, err)
	}
	log.Printf("[OK] Conectado exitosamente a PostgreSQL (%s:%s/%s)", dbHost, dbPort, dbName)

	// 3. Migración automática y carga de semillas iniciales (5 categorías NIC 16)
	if err := ejecutarMigracionYSemillas(db); err != nil {
		log.Fatalf("[FATAL] Fallo durante la migración o inicialización de datos: %v", err)
	}

	// 4. Inicialización de capas Modelo, Vista y Controlador
	activoModel := models.NewActivoModel(db)
	rutaVista := filepath.Join("views", "index.html")
	activoController, err := controllers.NewActivoController(activoModel, rutaVista)
	if err != nil {
		log.Fatalf("[FATAL] Error al cargar la plantilla de la Capa Vista (%s): %v", rutaVista, err)
	}

	// 5. Registro de rutas híbridas MVC (Vistas HTML + Endpoints API REST JSON)
	mux := http.NewServeMux()

	// Rutas de Vistas HTML interactivas
	mux.HandleFunc("/", activoController.Index)
	mux.HandleFunc("/activos", activoController.CrearActivo)
	mux.HandleFunc("/activos/reparar", activoController.RegistrarReparacion)
	mux.HandleFunc("/activos/estado", activoController.CambiarEstado)

	// Rutas API REST JSON listas para consumo desde Angular / TypeScript
	mux.HandleFunc("/api/activos", activoController.APIListarActivos)
	mux.HandleFunc("/api/dashboard", activoController.APIObtenerDashboard)

	direccion := ":" + appPort
	log.Printf("[SERVIDOR MVC] Aplicación ejecutándose en http://localhost%s", direccion)
	log.Printf("[API REST] Endpoints JSON disponibles en http://localhost%s/api/activos y http://localhost%s/api/dashboard", direccion, direccion)

	if err := http.ListenAndServe(direccion, mux); err != nil {
		log.Fatalf("[FATAL] El servidor HTTP se detuvo inesperadamente: %v", err)
	}
}

func obtenerEnv(clave, valorPorDefecto string) string {
	if valor, existe := os.LookupEnv(clave); existe && valor != "" {
		return valor
	}
	return valorPorDefecto
}

func ejecutarMigracionYSemillas(db *sql.DB) error {
	ddl := `
	CREATE TABLE IF NOT EXISTS activos (
		id SERIAL PRIMARY KEY,
		codigo_qr VARCHAR(50) UNIQUE NOT NULL,
		nombre VARCHAR(150) NOT NULL,
		categoria VARCHAR(60) NOT NULL,
		estado VARCHAR(30) NOT NULL,
		costo_inicial NUMERIC(12,2) NOT NULL,
		valor_residual NUMERIC(12,2) NOT NULL,
		vida_util_anios INT NOT NULL,
		meses_uso INT NOT NULL DEFAULT 0,
		reparaciones INT NOT NULL DEFAULT 0,
		custodio VARCHAR(100) NOT NULL,
		creado_en TIMESTAMP DEFAULT NOW()
	);`

	if _, err := db.Exec(ddl); err != nil {
		return fmt.Errorf("error creando tabla activos: %w", err)
	}
	log.Println("[MIGRACIÓN] Tabla 'activos' verificada en PostgreSQL.")

	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM activos;`).Scan(&total); err != nil {
		return fmt.Errorf("error verificando cantidad de activos: %w", err)
	}

	if total > 0 {
		log.Printf("[SEMILLAS] La tabla 'activos' ya contiene %d registros; se omite inserción inicial.", total)
		return nil
	}

	semillas := []models.Activo{
		{
			CodigoQR:      "ACT-QR-001",
			Nombre:        "Planta Administrativa y Bodega Central",
			Categoria:     "Edificaciones e Instalaciones",
			Estado:        "Operativo",
			CostoInicial:  185000.00,
			ValorResidual: 25000.00,
			VidaUtilAnios: 20,
			MesesUso:      48,
			Reparaciones:  2,
			Custodio:      "Ing. Carlos Mendoza",
		},
		{
			CodigoQR:      "ACT-QR-002",
			Nombre:        "Generador Industrial Trifásico 150 kVA",
			Categoria:     "Maquinaria y Equipo",
			Estado:        "En Mantenimiento",
			CostoInicial:  32500.00,
			ValorResidual: 3500.00,
			VidaUtilAnios: 10,
			MesesUso:      36,
			Reparaciones:  4,
			Custodio:      "Téc. Roberto Salazar",
		},
		{
			CodigoQR:      "ACT-QR-003",
			Nombre:        "Estaciones Modulares de Directorio (Set x8)",
			Categoria:     "Muebles y Enseres",
			Estado:        "Operativo",
			CostoInicial:  6800.00,
			ValorResidual: 680.00,
			VidaUtilAnios: 10,
			MesesUso:      30,
			Reparaciones:  1,
			Custodio:      "Lic. Andrea Paredes",
		},
		{
			CodigoQR:      "ACT-QR-004",
			Nombre:        "Servidor Rack Dell PowerEdge R750",
			Categoria:     "Equipos de Computación",
			Estado:        "Operativo",
			CostoInicial:  14200.00,
			ValorResidual: 1200.00,
			VidaUtilAnios: 3,
			MesesUso:      18,
			Reparaciones:  0,
			Custodio:      "Ing. Sofía Villavicencio",
		},
		{
			CodigoQR:      "ACT-QR-005",
			Nombre:        "Camioneta Pickup 4x4 Flota Logística",
			Categoria:     "Vehículos",
			Estado:        "Dañado",
			CostoInicial:  38900.00,
			ValorResidual: 7780.00,
			VidaUtilAnios: 5,
			MesesUso:      42,
			Reparaciones:  5,
			Custodio:      "Sr. Javier Morales",
		},
	}

	insertSQL := `
		INSERT INTO activos (
			codigo_qr, nombre, categoria, estado, costo_inicial,
			valor_residual, vida_util_anios, meses_uso, reparaciones, custodio
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);`

	tx, err := db.Begin()
	if err != nil {
		return err
	}

	for _, s := range semillas {
		if _, err := tx.Exec(
			insertSQL,
			s.CodigoQR,
			s.Nombre,
			s.Categoria,
			s.Estado,
			s.CostoInicial,
			s.ValorResidual,
			s.VidaUtilAnios,
			s.MesesUso,
			s.Reparaciones,
			s.Custodio,
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("error insertando semilla %s: %w", s.CodigoQR, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	log.Println("[SEMILLAS] Se insertaron 5 activos fijos iniciales (1 por categoría NIC 16).")
	return nil
}
