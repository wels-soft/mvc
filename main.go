package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/wels-soft/mvc/controllers"
	"github.com/wels-soft/mvc/models"
)

func main() {
	// 1. Carga de variables de entorno (.env opcional en producción si usa systemd EnvironmentFile)
	if err := godotenv.Load(); err != nil {
		log.Println("[INFO] Archivo .env local no encontrado; leyendo variables de entorno del sistema.")
	}

	dbHost := obtenerEnv("DB_HOST", "localhost")
	dbPort := obtenerEnv("DB_PORT", "5432")
	dbUser := obtenerEnv("DB_USER", "postgres")
	dbPass := obtenerEnv("DB_PASS", "")
	dbName := obtenerEnv("DB_NAME", "activos_mvc")
	dbSSLMode := obtenerEnv("DB_SSLMODE", "disable")
	appPort := obtenerEnv("APP_PORT", "8085")

	// 2. Conexión a PostgreSQL
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		dbHost, dbPort, dbUser, dbPass, dbName, dbSSLMode,
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("[FATAL] Error al inicializar driver PostgreSQL: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("[FATAL] No fue posible conectar con PostgreSQL (%s:%s/%s): %v", dbHost, dbPort, dbName, err)
	}
	log.Printf("[OK] Conexión establecida con PostgreSQL (%s:%s/%s)", dbHost, dbPort, dbName)

	// 3. Limpieza segura de esquemas ficticios previos y migración limpia (cero datos semilla)
	if err := inicializarEsquemaLimpio(db); err != nil {
		log.Fatalf("[FATAL] Error durante la preparación del esquema PostgreSQL: %v", err)
	}

	// 4. Inyección de dependencias MVC: Modelo -> Controlador -> Vistas
	activoModel := models.NewActivoModel(db)
	activoController, err := controllers.NewActivoController(activoModel, "views")
	if err != nil {
		log.Fatalf("[FATAL] Error al compilar las plantillas de views/: %v", err)
	}

	// 5. Registro de rutas del sistema MVC
	mux := http.NewServeMux()

	// Vistas principales (Dashboard en raíz + 6 pestañas de categorías)
	mux.HandleFunc("/", activoController.Dashboard)
	mux.HandleFunc("/categoria/", activoController.VerCategoria)

	// Operaciones CRUD con transacciones ACID
	mux.HandleFunc("/activos/crear", activoController.CrearActivo)
	mux.HandleFunc("/activos", activoController.CrearActivo)
	mux.HandleFunc("/activos/actualizar", activoController.ActualizarActivo)
	mux.HandleFunc("/activos/eliminar", activoController.EliminarActivo)

	// Endpoints JSON auxiliares
	mux.HandleFunc("/api/dashboard", activoController.APIDashboard)
	mux.HandleFunc("/api/activos", activoController.APIActivos)

	addr := ":" + appPort
	log.Printf("[SERVIDOR MVC] Escuchando en http://localhost%s (sin datos semilla)", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[FATAL] Servidor detenido: %v", err)
	}
}

func obtenerEnv(clave, defecto string) string {
	if val, ok := os.LookupEnv(clave); ok && val != "" {
		return val
	}
	return defecto
}

// inicializarEsquemaLimpio elimina tablas/registros ficticios heredados (activos_fijos o esquema previo con semillas)
// y garantiza la existencia de las tablas limpias `activos` y `auditoria_movimientos` sin insertar datos de prueba.
func inicializarEsquemaLimpio(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Eliminar tabla de pruebas anterior `activos_fijos` si existiera
	if _, err := tx.Exec(`DROP TABLE IF EXISTS activos_fijos CASCADE;`); err != nil {
		return fmt.Errorf("error limpiando tabla heredada activos_fijos: %w", err)
	}

	// 2. Verificar si existe una tabla `activos` del esquema antiguo (con codigo_qr/datos semilla) y recrearla limpia
	var existeTablaActivos bool
	if err := tx.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'activos'
		);
	`).Scan(&existeTablaActivos); err != nil {
		return err
	}

	if existeTablaActivos {
		var tieneColumnaCodigo bool
		if err := tx.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public' AND table_name = 'activos' AND column_name = 'codigo'
			);
		`).Scan(&tieneColumnaCodigo); err != nil {
			return err
		}

		if !tieneColumnaCodigo {
			log.Println("[LIMPIEZA] Esquema anterior detectado en tabla 'activos'; recreando estructura limpia en $0.00.")
			if _, err := tx.Exec(`DROP TABLE IF EXISTS activos CASCADE;`); err != nil {
				return fmt.Errorf("error eliminando esquema anterior de activos: %w", err)
			}
		}
	}

	// 3. Crear tabla principal `activos`
	ddlActivos := `
	CREATE TABLE IF NOT EXISTS activos (
		id SERIAL PRIMARY KEY,
		codigo VARCHAR(60) UNIQUE NOT NULL,
		nombre VARCHAR(180) NOT NULL,
		categoria VARCHAR(60) NOT NULL,
		cantidad INT NOT NULL CHECK (cantidad > 0),
		valor_unitario NUMERIC(14,2) NOT NULL CHECK (valor_unitario >= 0),
		valor_total NUMERIC(14,2) NOT NULL CHECK (valor_total >= 0),
		vida_util_anios INT NOT NULL DEFAULT 0,
		fecha_adquisicion DATE NOT NULL,
		observacion TEXT NOT NULL DEFAULT '',
		creado_en TIMESTAMP NOT NULL DEFAULT NOW()
	);`
	if _, err := tx.Exec(ddlActivos); err != nil {
		return fmt.Errorf("error creando tabla activos: %w", err)
	}

	// 4. Crear tabla relacionada `auditoria_movimientos`
	ddlAuditoria := `
	CREATE TABLE IF NOT EXISTS auditoria_movimientos (
		id SERIAL PRIMARY KEY,
		activo_id INT NULL,
		accion VARCHAR(20) NOT NULL CHECK (accion IN ('CREAR', 'EDITAR', 'ELIMINAR')),
		categoria VARCHAR(60) NOT NULL,
		detalle TEXT NOT NULL,
		monto_afectado NUMERIC(14,2) NOT NULL DEFAULT 0,
		fecha TIMESTAMP NOT NULL DEFAULT NOW()
	);`
	if _, err := tx.Exec(ddlAuditoria); err != nil {
		return fmt.Errorf("error creando tabla auditoria_movimientos: %w", err)
	}

	// 5. Índices de rendimiento para consultas por categoría y bitácora reciente
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_activos_categoria ON activos(categoria);`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_fecha ON auditoria_movimientos(fecha DESC, id DESC);`); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	log.Println("[ESQUEMA OK] Tablas 'activos' y 'auditoria_movimientos' listas (0 datos semilla).")
	return nil
}
