---
PLAN: "fix: un módulo declara los índices de sus tablas y toda base los crea; una lectura sin índice se avisa (bug-fix-flow §2)"
EXECUTOR: local
REVIEWER: none
---

> Leer AGENTS.md en la raíz de cada repo antes de cambiar algo.
> **Ejecución local:** al empezar, poner `[<Agente> · AAAA-MM-DD HH:MM] 🟡` al inicio del estado del paso 72 en
> `webtyp/docs/EXECUTION_ORDER_MASTER_PLAN.md`; al pasar la verificación final, `✅ local · <verificación en una línea>`
> y detenerse. En ese archivo cambiar **solo** la fila 72 (volver a leerlo del disco antes de guardar).
> Como los cambios aún no se publican, cada repo consumidor apunta a la copia local con `replace webtyp.com/<dep> => ../<dep>`
> en su `go.mod` (y en `tests/go.mod` si tiene módulo aparte), sin tocar `go.sum` a mano.
> Nunca push, tag ni publicar salvo que el dueño lo pida. Respetar el trabajo local de otras olas: nunca `git stash`,
> `git reset`, `git restore` ni `git checkout -- <archivo>`; nunca escribir hashes a mano en `go.mod`/`go.sum`. No
> preguntar a mitad de camino: lo que falle va a «Bloqueos» del master.

# Índices declarados en el modelo

Repos, en este orden: `webtyp/model`, `webtyp/definitioncheck`, `webtyp/definitionc`, `webtyp/ddl`,
`webtyp/postgres`, `webtyp/sqlt`, `webtyp/sqlite`, `webtyp/dataimport`, `webtyp/sqlmcp`, `webtyp/ormcp`,
`webtyp/orm`, `webtyp/appkit`, el barrido (`veltylabs/modules/*`), `webtyp/devskills`, `veltylabs/mjosefa-cms`.
(`webtyp/storage/mem` y `webtyp/indexdb` no implementan `ddl.Compiler`, así que no requieren cambios.)

## Por qué

Medido (planificador, 2026-12-16, base `mjosefa` en `pg14-dev`): `pastdb` tarda ~20 min por corrida.
`pg_stat_user_tables`: `client` 318.661 recorridos completos y 14.649 millones de filas leídas; `staff_member`
1.262.940 recorridos; `service` 886.287. `client` solo tiene índice en `id` (`patient_pkey`), igual que
`reservation` y `medical_history`. La búsqueda de RUT de `client_directory` (`rule_client_create.go:31`,
`sameDocument`) tarda 6,1 ms y descarta 45.973 filas en cada paciente importado o creado.

El hueco: un módulo **no tiene cómo declarar un índice**. `model.FieldDB` solo tiene `Unique` (una columna), y por
eso `client_directory/definition.go:14` deja el RUT sin restricción. `ddl.Sync` crea tablas y columnas, nunca
índices; el único índice automático (claves foráneas, `postgres/compiler.go:44-52`) está en el volcado de esquema,
no en `Sync`. Nada avisa cuando una lectura filtra por columnas sin índice.

## Contrato nuevo (revisión del dueño)

En `webtyp/model` (archivo nuevo `index.go`):

```go
// Index is an index a table declares: the database finds rows by these columns without reading the whole table.
// Fields are column names of the same Definition, in order: a read that filters by the first one (and the next ones)
// uses it. Unique also refuses two rows with the same values in all of them (per tenant: put tenant_id first).
// SQL databases create it (ddl.Sync); the browser's indexdb ignores it, because a device keeps only its own scope.
//
//	Indexes: []model.Index{{Fields: []string{"tenant_id", "document_type", "rut"}}}
type Index struct {
	Fields []string
	Unique bool
}

// Indexed is implemented by generated models whose Definition declares Indexes (definitionc).
type Indexed interface {
	Indexes() []Index
}
```

`model.Definition` gana el campo `Indexes []Index`, con ese mismo comentario abreviado y el ejemplo.

Nombre del índice en la base: `idx_<tabla>_<campo1>_<campo2>…` (`ux_` si es `Unique`). Función
`model.IndexName(table string, ix Index) string` en `index.go`, usada por `ddl` y los compiladores (un solo lugar).

## Etapa 1 — `webtyp/model`

1. `index.go` con `Index`, `Indexed`, `IndexName` (paquete isomórfico: usar `webtyp.com/fmt` —p. ej. `fmt.JoinSlice`—, nunca `strings` de stdlib); campo `Indexes` en `Definition` (`definition.go`).
2. Pruebas (`tests/`): `IndexName("client", Index{Fields: []string{"tenant_id", "rut"}})` = `idx_client_tenant_id_rut`;
   con `Unique: true` = `ux_client_tenant_id_rut`.
3. `gotest` verde.

## Etapa 2 — `webtyp/definitioncheck`

Reglas nuevas en `rules.go` (mensajes como constantes, mismo estilo que `rules.go:10`; sin `map`, usar recorridos lineales; evaluar `len(ix.Fields) == 0` antes que los demás), cada una con su prueba roja primero:
- `errIndexNoFields = "an Index needs at least one field: "` (+ nombre del modelo).
- `errIndexUnknownField = "an Index names a field the Definition does not have: "` (+ modelo.campo).
- `errIndexDuplicateField = "an Index repeats a field: "` (+ modelo.campo).
- `errIndexRepeated = "two Indexes have the same fields: "` (+ modelo y campos).
- `errIndexNameTooLong = "an Index name is longer than 63 characters (PostgreSQL's limit), use fewer fields: "`
  (+ `IndexName`).

Correr `langc sync .` y completar las traducciones nuevas en `lang.json` (cero claves vacías y cero avisos de reúso). `gotest` verde.

## Etapa 3 — `webtyp/definitionc`

1. `generator.go` (`StructInfo`, `:72`): agregar `Indexes []model.Index`.
2. `parse_definition.go` (junto a `ExternalCalls`, `:132`): la clave `Indexes` llama a `parseIndexes(varName, kv.Value)` (mismo patrón que `parseExternalCalls`, `:599`) para leer el literal `[]model.Index{{Fields: []string{…}, Unique: …}}` en `info.Indexes`.
3. `generator.go` (`checkResolved`, `:268`): pasar `Indexes: info.Indexes` en `model.Definition{…}` para que `definitioncheck.CheckRules(def)` rechace índices inválidos al generar.
4. `generate.go` (dentro de `if !info.NoDB`, `:399`, junto a `SchemaExt()`): si `len(info.Indexes) > 0`, emitir
   `func (*X) Indexes() []model.Index { return XModel.Indexes }`.
5. Prueba de generación (y prueba de rechazo de un `Index` inválido vía `CheckRules`). `gotest` verde. Reinstalar con
   `go install ./cmd/definitionc` desde la copia local.

## Etapa 4 — `webtyp/ddl`

1. `compiler.go`: `OpCreateIndex` al final de la lista de `Op` y, en `Stmt`, el campo `Index *model.Index`
   (comentario: «for OpCreateIndex»).
2. `schema.go`: `SchemaInspector` gana `Indexes(table string) ([]string, error)` (nombres de índices de una tabla). Actualizar `memSnapshot` en `backup_test.go` (`func (*memSnapshot) Indexes(string) ([]string, error) { return nil, nil }`).
3. `sync.go` `syncModel` (`:112`): agregar `syncIndexes(m model.Model) error` que, si `m` cumple `model.Indexed`, emite un `OpCreateIndex` por índice (`CREATE … IF NOT EXISTS`: se puede correr siempre). **Llamarlo en las tres salidas hacia `syncTextSearch(m)`** (`:130` sin `TableIntrospector`, `:175` sin `prober` y `:214` al final — o unificar el cierre en un helper que corra `syncIndexes` y luego `syncTextSearch`). Aditivo, como las columnas: un índice que se deja de declarar **no** se borra (documentarlo en el README).
4. `conformance/conformance.go`: caso `sync_creates_declared_indexes` — ejecuta `Sync` sobre un modelo que implementa `model.Indexed` y, si `conn` cumple `ddl.SchemaInspector`, comprueba que `Indexes(table)` contiene los nombres esperados (así los adaptadores sin `SchemaInspector`, como D1, siguen compilando y pasando).
5. `gotest` verde.

## Etapa 5 — `webtyp/postgres`, `webtyp/sqlt`, `webtyp/sqlite` y mocks de `SchemaInspector`

1. `CompileDDL` con `OpCreateIndex` (si falta `s.Table`, `s.Index == nil` o `len(s.Index.Fields) == 0`, devolver error con el patrón de cada compilador: `errNameMissing` + `stmtCreateIndex = "CREATE INDEX"` en `postgres/translate.go`; `errIncomplete` + `stmtCreateIndex = "CREATE INDEX"` en `sqlt/translate.go`):
   - `webtyp/postgres` (`translate.go`): con `quoteIdent` como el resto del compilador:
     `CREATE [UNIQUE ]INDEX IF NOT EXISTS "<IndexName>" ON "<tabla>" ("<c1>", "<c2>")`.
   - `webtyp/sqlt` (`translate.go`): sin comillas como el resto del compilador:
     `CREATE [UNIQUE ]INDEX IF NOT EXISTS <IndexName> ON <tabla> (<c1>, <c2>)`.
2. `ExportDDL` (`postgres/compiler.go` y `sqlt/compiler.go`): si `m` cumple `model.Indexed`, emitir también cada índice declarado vía `c.CompileDDL(ddl.Stmt{Op: ddl.OpCreateIndex, Table: m.ModelName(), Index: &ix}, m)`.
3. `SchemaInspector.Indexes(table string) ([]string, error)`:
   - `webtyp/postgres` (`introspect.go` en `*PostgresAdapter` y `tx.go` en `*PostgresTx`; `*snapshot` en `backup.go` lo hereda al embeber `*PostgresAdapter`): `SELECT indexname FROM pg_indexes WHERE schemaname = 'public' AND tablename = $1 ORDER BY indexname`.
   - `webtyp/sqlite` (`introspect.go` en `*sqliteConn` y `*sqliteTxExecutor`): `SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = ? ORDER BY name`.
4. Actualizar los mocks de test que implementan `ddl.SchemaInspector` (`Indexes(string) ([]string, error) { return nil, nil }`):
   - `webtyp/dataimport/tests/snapshot_test.go` (`memSnapshot`)
   - `webtyp/sqlmcp/daemon_test.go` (`mockConn`)
   - `webtyp/ormcp/daemon_test.go` (`mockInspector`)
5. Pasar la conformidad de `ddl` (`postgres` y `sqlite`). `gotest` verde en `postgres`, `sqlt`, `sqlite`, `dataimport`, `sqlmcp` y `ormcp`.

Nota en el README de `ddl`: crear un índice dentro de `Sync` bloquea escrituras en esa tabla mientras se crea (en
`client`, 46 mil filas, menos de un segundo); `CONCURRENTLY` no cabe en la transacción de `Sync`.

## Etapa 6 — `webtyp/orm`: avisar de una lectura sin índice

1. `func (d *DB) WithUnindexedReport(report func(table string, fields []string)) *DB`: devuelve una copia superficial de `d` con `report` guardado.
2. En `qb.go`, toda lectura (`QB.ReadOne` `:117` y `QB.readRows` `:163`; `store.go` pasa por `QB` y `db.go` no tiene métodos de lectura) llama al mismo helper `qb.db.checkUnindexed(qb.model, qb.conds)`:
   - Recoge los nombres de columna de las condiciones con `c.Operator() == "="`, ignorando `model.FieldTextSearch`.
   - Si no hay ninguna columna `Eq` (p. ej. `ReadAll` sin filtro, búsqueda solo por `text_search`, o paginación `Gt` por cursor), **no** avisa.
   - Si **ninguna** de esas columnas es la primera de: la clave primaria (primer campo `IsPK()` en `m.Schema()`), un campo `IsUnique()` o un `model.Index` declarado en `m.(model.Indexed)`, llama a `report(m.ModelName(), cols)`. (Las claves foráneas `Ref` **no** cuentan como cubiertas porque `ddl.Sync` no crea índices automáticos para `Ref`.)
3. `Tx` (`tx.go:30`): copiar `report` al `txDB` de la transacción (`&DB{conn: boundConn{…}, unindexed: d.unindexed}`).
4. Pruebas (`tests/`): modelo con índice `{tenant_id, rut}`: leer por `rut` → avisa (`rut` no es primera); por
   `tenant_id, rut` → no; por `id` → no; `ReadAll` sin filtro `Eq` → no; dentro de `Tx` → avisa igual; sin `report` → nada.
5. `gotest` verde.

## Etapa 7 — `webtyp/appkit`

`backend/build.go`, donde arma `d.DB` (`:111` y tras `changelog`, `:124`): envolver ambos con el mismo `WithUnindexedReport(report)` (un solo cierre compartido con `sync.Mutex` y lista/deduplicación por tabla+columnas) que anota **una vez** por combinación tabla+columnas: `app.Log(msgUnindexedRead, table, fields)` con
`msgUnindexedRead = "appkit: a read filters by columns no index covers, declare one in the Definition:"`.
Prueba en `appkit/tests/`. `gotest` verde.

## Etapa 8 — barrido (`veltylabs/modules/*`)

1. `client_directory/definition.go`: `Indexes: []model.Index{{Fields: []string{"tenant_id", "document_type", "rut"}}}`
   en `ClientModel` (no `Unique`: el RUT repetido lo sigue rechazando la regla `sameDocument`, que también mira
   `document_country` y excluye `DocumentUnverified`). Actualizar el comentario de `definition.go:14`.
2. Los demás índices: **la lista exacta la deja el planificador aquí tras el paso 71** (las consultas que más
   tiempo suman, medidas con `pg_stat_statements`). No declarar índices fuera de esa lista.
3. `definitionc` en cada módulo tocado; `gotest` en cada uno.

## Etapa 9 — `webtyp/devskills`

En `skills/module-layout/SKILL.md` (en **inglés**, fila `definition.go` de la tabla de archivos raíz), agregar una línea:
`Every column a rule or screen filters by belongs in Indexes of its Definition; appkit logs (msgUnindexedRead) any read not covered by an index.`
En `framework-map`, nada cambia de dominio. Correr el sync de **devskills** (reinstalar `devskills` desde la copia
local antes: `go install ./cmd/devskills`).

## Verificación final

| # | Repo | Comprobación |
|---|---|---|
| 1 | `model`, `definitioncheck`, `definitionc`, `ddl`, `postgres`, `sqlt`, `sqlite`, `dataimport`, `sqlmcp`, `ormcp`, `orm`, `appkit` | `gotest` verde en cada uno |
| 2 | módulos del barrido | `gotest` verde; `definition_gen.go` con `Indexes()` |
| 3 | `mjosefa-cms` | `go run ./migrate`; `db_query` `SELECT indexname FROM pg_indexes WHERE tablename = 'client'` muestra `idx_client_tenant_id_document_type_rut` |
| 4 | `mjosefa-cms` | `EXPLAIN ANALYZE SELECT id FROM client WHERE tenant_id = '<tenant>' AND document_type = 'rut' AND rut = '11111111-1'` usa `Index Scan` (anotar el tiempo) |
| 5 | `mjosefa-cms` | `time go run ./migrate/pastdb` una vez: anotar el tiempo y comparar con ~20 min |
| 6 | `mjosefa-cms` en vivo | `start_development`; `app_get_logs` sin `msgUnindexedRead` para las tablas del barrido (anotar las que queden) |
