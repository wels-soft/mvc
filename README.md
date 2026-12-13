# Sistema de Control de Activos Fijos, Depreciaciones (NIC 16) y Dashboards Interactivos en Go (MVC)

Aplicación web empresarial y modular desarrollada en **Go** (`github.com/wels-soft/mvc`) que implementa y evidencia en tiempo real el patrón arquitectónico **Modelo-Vista-Controlador (MVC)** aplicado al control contable y operativo de **Propiedades, Planta y Equipo (NIC 16)** sobre **PostgreSQL**.

El sistema expone una **arquitectura híbrida**:
1. **Renderizado Server-Side (SSR)** mediante plantillas nativas `html/template` sin dependencias externas, incluyendo un **Panel Inspector de Arquitectura MVC en tiempo real** que traza cada petición desde la Vista hasta la consulta SQL ejecutada.
2. **API RESTful en JSON** (`/api/activos` y `/api/dashboard`) con soporte CORS lista para integrarse con clientes SPA en **Angular / TypeScript**.

---

## 1. Arquitectura de Carpetas y Responsabilidades

```text
mvc/
├── main.go                           # Punto de entrada, configuración .env, migración DDL, semillas y enrutamiento
├── models/
│   └── activo_model.go               # Capa Modelo: entidades, motor lineal NIC 16 y consultas SQL exclusivas
├── controllers/
│   └── activo_controller.go          # Capa Controlador: validación HTTP, trazabilidad MVC y despacho HTML/JSON (0% SQL)
├── views/
│   └── index.html                    # Capa Vista: Dashboard KPI, formulario/tabla interactiva e Inspector MVC fijo
├── .env.example                      # Plantilla de variables de entorno
├── .gitignore                        # Exclusión de credenciales (.env) y binarios compilados
├── go.mod                            # Definición del módulo Go y dependencias
└── README.md                         # Documentación técnica, guía Linux y bibliografía APA 7
```

---

## 2. Diagrama de Flujo de Arquitectura MVC

```mermaid
flowchart LR
    subgraph Cliente["Cliente Web / SPA Angular"]
        U["Navegador HTML5"]
        A["Frontend Angular/TS"]
    end

    subgraph GoApp["Servidor Go (github.com/wels-soft/mvc)"]
        R["Enrutador HTTP (main.go)"]
        C["Capa Controlador\ncontrollers/activo_controller.go\n(Validación + Traza MVC, 0% SQL)"]
        M["Capa Modelo\nmodels/activo_model.go\n(Cálculo NIC 16 + Consultas SQL)"]
        V["Capa Vista\nviews/index.html\n(Dashboard + Tabla + Inspector MVC)"]
    end

    subgraph Datos["Persistencia Relacional"]
        PG[("PostgreSQL\nTabla: activos")]
    end

    U -- "1a. GET / | POST /activos*" --> R
    A -- "1b. GET /api/activos | /api/dashboard" --> R
    R -- "2. Despacha petición" --> C
    C -- "3. Invoca método de dominio" --> M
    M -- "4. Ejecuta SQL parametrizado ($1..$n)" --> PG
    PG -- "5. Retorna filas / confirmación" --> M
    M -- "6. Entidades + Depreciación NIC 16 + SQL Trace" --> C
    C -- "7a. VistaDatos + TrazaMVC" --> V
    V -- "8a. HTML5 + CSS Corporativo" --> U
    C -- "7b. Serialización JSON + CORS" --> A
```

### Flujo de Trazabilidad en Tiempo Real
En cada operación (`GET /`, `POST /activos`, `POST /activos/reparar`, `POST /activos/estado`), el Controlador captura la cadena exacta de ejecución y la inyecta en el **Bloque C (Inspector MVC)** de la interfaz:

```text
[Vista: views/index.html] ──► [Controlador: ActivoController.<Método>()] ──► [Modelo: ActivoModel.<Método>()] ──► [PostgreSQL: Sentencia SQL]
```

---

## 3. Cálculo Contable de Depreciación Lineal (NIC 16)

Conforme a la **Norma Internacional de Contabilidad 16 (Propiedades, Planta y Equipo)**, el importe depreciable de un activo se distribuye de forma sistemática a lo largo de su vida útil estimada:

$$\text{Importe Depreciable} = \max(0,\; \text{Costo Inicial} - \text{Valor Residual})$$

$$\text{Depreciación Acumulada} = \min\left(\text{Importe Depreciable},\; \frac{\text{Costo Inicial} - \text{Valor Residual}}{\text{Vida Útil (años)} \times 12} \times \text{Meses de Uso}\right)$$

$$\text{Valor Neto en Libros} = \text{Costo Inicial} - \text{Depreciación Acumulada}$$

Esta regla de negocio reside encapsulada en `Activo.CalcularDepreciacionNIC16()` dentro de `models/activo_model.go`, garantizando consistencia tanto en la interfaz HTML como en los endpoints `/api/*`.

---

## 4. Catálogo de Rutas Híbridas (HTML + REST JSON)

| Método | Ruta | Capa Vista / Salida | Método del Controlador | Método del Modelo |
| :--- | :--- | :--- | :--- | :--- |
| `GET` | `/` | `views/index.html` | `ActivoController.Index` | `ListarActivos()` + `ObtenerEstadisticasDashboard()` |
| `POST` | `/activos` | Redirección PRG a `/` | `ActivoController.CrearActivo` | `CrearActivo(activo)` |
| `POST` | `/activos/reparar` | Redirección PRG a `/` | `ActivoController.RegistrarReparacion` | `RegistrarReparacion(id)` |
| `POST` | `/activos/estado` | Redirección PRG a `/` | `ActivoController.CambiarEstado` | `CambiarEstado(id, estado)` |
| `GET` | `/api/activos` | `application/json` | `ActivoController.APIListarActivos` | `ListarActivos()` |
| `GET` | `/api/dashboard` | `application/json` | `ActivoController.APIObtenerDashboard` | `ObtenerEstadisticasDashboard()` |

---

## 5. Guía de Despliegue en Linux (Ubuntu / Debian)

### 5.1. Instalación de Requisitos (Go y PostgreSQL)
```bash
sudo apt update && sudo apt upgrade -y
sudo apt install -y git curl postgresql postgresql-contrib golang-go
sudo systemctl enable --now postgresql
```

### 5.2. Creación de Base de Datos y Usuario en PostgreSQL
```bash
sudo -u postgres psql << 'EOF'
CREATE USER wels_mvc WITH PASSWORD 'ClaveSeguraProduccion2026!';
CREATE DATABASE activos_mvc OWNER wels_mvc ENCODING 'UTF8';
GRANT ALL PRIVILEGES ON DATABASE activos_mvc TO wels_mvc;
EOF
```

### 5.3. Clonación, Configuración y Compilación del Binario
```bash
sudo mkdir -p /opt/activos-mvc
sudo chown -R $USER:$USER /opt/activos-mvc
git clone https://github.com/wels-soft/mvc.git /opt/activos-mvc
cd /opt/activos-mvc

cp .env.example .env
nano .env
# Ajustar DB_USER=wels_mvc, DB_PASS=ClaveSeguraProduccion2026!, DB_NAME=activos_mvc, APP_PORT=8085

go mod tidy
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o mvc .
chmod +x /opt/activos-mvc/mvc
```

> Al iniciar por primera vez, `main.go` ejecutará automáticamente la migración `CREATE TABLE IF NOT EXISTS activos (...)` e insertará **5 activos iniciales** (uno por categoría NIC 16) si la tabla se encuentra vacía.

### 5.4. Configuración como Servicio con `systemd`
Crear el archivo `/etc/systemd/system/activos-mvc.service`:

```ini
[Unit]
Description=Servicio Web MVC de Control de Activos Fijos (NIC 16) en Go
After=network.target postgresql.service
Requires=postgresql.service

[Service]
Type=simple
User=www-data
Group=www-data
WorkingDirectory=/opt/activos-mvc
ExecStart=/opt/activos-mvc/mvc
Restart=on-failure
RestartSec=5
EnvironmentFile=/opt/activos-mvc/.env

[Install]
WantedBy=multi-user.target
```

Asignar permisos de lectura y activar el servicio:
```bash
sudo chown -R www-data:www-data /opt/activos-mvc
sudo chmod 600 /opt/activos-mvc/.env
sudo systemctl daemon-reload
sudo systemctl enable --now activos-mvc.service
sudo systemctl status activos-mvc.service
```

La aplicación quedará operativa en `http://<IP_SERVIDOR>:8085` y los endpoints JSON en `http://<IP_SERVIDOR>:8085/api/activos` y `http://<IP_SERVIDOR>:8085/api/dashboard`.

---

## 6. Referencias Bibliográficas (Formato APA 7.ª Edición)

* Donovan, A. A. A., & Kernighan, B. W. (2015). *The Go programming language*. Addison-Wesley Professional.
* Edwards, A. (2024). *Let's Go: Learn to build professional web applications with Go* (2nd ed.). Alex Edwards.
* Fowler, M. (2002). *Patterns of enterprise application architecture*. Addison-Wesley Professional.
* International Accounting Standards Board. (2023). *Norma Internacional de Contabilidad 16: Propiedades, Planta y Equipo (NIC 16)*. IFRS Foundation. https://www.ifrs.org/issued-standards/list-of-standards/ias-16-property-plant-and-equipment/
* Krasner, G. E., & Pope, S. T. (1988). A description of the model-view-controller user interface paradigm in the Smalltalk-80 system. *Journal of Object-Oriented Programming*, *1*(3), 26–49.
* PostgreSQL Global Development Group. (2025). *PostgreSQL 17 documentation*. https://www.postgresql.org/docs/current/
* Reenskaug, T. (1979). *Models-views-controllers* [Nota técnica]. Xerox Palo Alto Research Center (PARC).
