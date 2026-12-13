# Sistema de Control Patrimonial de Activos Fijos en Go (Arquitectura MVC + Transacciones ACID)

Aplicación web empresarial desarrollada en **Go** (`github.com/wels-soft/mvc`) sobre **PostgreSQL**, estructurada estrictamente bajo el patrón **Modelo-Vista-Controlador (MVC)** con operaciones **CRUD completas**, auditoría automática mediante **transacciones SQL ACID (`BEGIN` / `COMMIT` / `ROLLBACK`)**, tabla referencial de vida útil del **SRI** y arranque limpio en cero (`$0.00` y `0` activos ficticios).

---

## 1. Estructura Modular del Proyecto

```text
mvc/
├── main.go                           # Punto de entrada, limpieza de esquemas heredados, migración DDL y rutas HTTP
├── models/
│   └── activo_model.go               # Capa Modelo: catálogo SRI, cálculo contable y transacciones SQL ACID
├── controllers/
│   └── activo_controller.go          # Capa Controlador: validación HTTP, cookies flash y despacho MVC (0% SQL)
├── views/
│   ├── layout.html                   # Plantilla maestra: navegación de 7 pestañas y botón discreto "Inspector MVC"
│   ├── dashboard.html                # Vista Dashboard (/): KPIs, distribución en 6 categorías y bitácora ACID
│   └── categoria.html                # Vista por Categoría (/categoria/{slug}): alta, edición modal y eliminación
├── .env.example                      # Ejemplo de variables de entorno
├── .gitignore                        # Exclusión de archivos sensibles (.env) y binarios compilados
├── go.mod                            # Definición del módulo y dependencias
└── README.md                         # Documentación técnica y guía de despliegue
```

---

## 2. Flujo Arquitectónico MVC y Transacciones ACID

```mermaid
flowchart LR
    U["Navegador Web\n(https://mvc.welssoft.net)"] -- "GET / | GET /categoria/{slug}\nPOST /activos/*" --> C["Controlador\ncontrollers/activo_controller.go\n(Validación + Cookie Flash, 0% SQL)"]
    C -- "Invoca método" --> M["Modelo\nmodels/activo_model.go\n(Reglas SRI + Transacciones ACID)"]
    M -- "BEGIN;\nINSERT/UPDATE/DELETE activos;\nINSERT auditoria_movimientos;\nCOMMIT;" --> PG[("PostgreSQL\nactivos +\nauditoria_movimientos")]
    PG -- "Confirmación ACID" --> M
    M -- "Datos + Traza SQL" --> C
    C -- "ContextoVista" --> V["Vistas Modulares\nviews/layout.html +\ndashboard.html / categoria.html"]
    V -- "HTML5 + Inspector MVC" --> U
```

---

## 3. Esquema Relacional y Tabla Referencial SRI

### Tablas en PostgreSQL
1. **`activos`**: `id` (`SERIAL PK`), `codigo` (`VARCHAR UNIQUE`), `nombre` (`VARCHAR`), `categoria` (`VARCHAR`), `cantidad` (`INT`), `valor_unitario` (`NUMERIC`), `valor_total` (`NUMERIC`), `vida_util_anios` (`INT`), `fecha_adquisicion` (`DATE`), `observacion` (`TEXT`), `creado_en` (`TIMESTAMP`).
2. **`auditoria_movimientos`**: `id` (`SERIAL PK`), `activo_id` (`INT NULL`), `accion` (`'CREAR' | 'EDITAR' | 'ELIMINAR'`), `categoria` (`VARCHAR`), `detalle` (`TEXT`), `monto_afectado` (`NUMERIC`), `fecha` (`TIMESTAMP`).

### Navegación y Vida Útil Referencial SRI
| Pestaña | Ruta | Vida Útil SRI | Tasa Referencial Anual |
| :--- | :--- | :---: | :---: |
| **Dashboard** | `/` | — | Consolidado global + auditoría |
| **Terrenos** | `/categoria/terrenos` | `0 años` | No depreciable |
| **Edificios** | `/categoria/edificios` | `20 años` | `5.00%` |
| **Maquinaria y Equipos** | `/categoria/maquinaria` | `10 años` | `10.00%` |
| **Muebles y Enseres** | `/categoria/muebles` | `10 años` | `10.00%` |
| **Computación** | `/categoria/computacion` | `3 años` | `33.33%` |
| **Vehículos** | `/categoria/vehiculos` | `5 años` | `20.00%` |

---

## 4. Despliegue y Actualización en Linux (`systemd`)

```bash
cd /opt/activos-mvc
git pull origin main
go mod tidy
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o mvc .
sudo systemctl restart activos-mvc.service
```

Al iniciar, el binario elimina de forma segura cualquier tabla de pruebas anterior (`activos_fijos` o esquema legado con semillas) y deja listas las tablas `activos` y `auditoria_movimientos` arrancando limpiamente en `$0.00` y `0` activos, preservando en futuros reinicios todos los registros reales ingresados por el usuario.

---

## 5. Referencias Bibliográficas (APA 7.ª Edición)

* Donovan, A. A. A., & Kernighan, B. W. (2015). *The Go programming language*. Addison-Wesley Professional.
* Fowler, M. (2002). *Patterns of enterprise application architecture*. Addison-Wesley Professional.
* Krasner, G. E., & Pope, S. T. (1988). A description of the model-view-controller user interface paradigm in the Smalltalk-80 system. *Journal of Object-Oriented Programming*, *1*(3), 26–49.
* PostgreSQL Global Development Group. (2025). *PostgreSQL 17 documentation: Transaction isolation and ACID compliance*. https://www.postgresql.org/docs/current/transaction-iso.html
* Servicio de Rentas Internas del Ecuador. (2024). *Reglamento para la Aplicación de la Ley de Régimen Tributario Interno (Art. 28: Depreciación de activos fijos)*. Registro Oficial del Ecuador.
