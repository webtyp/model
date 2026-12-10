---
PLAN: "feat: a field marked EncryptedOnDevice is sealed in the device's database — model flag, definitionc, definitioncheck, outbox payload, new repo columncipher (S2, S3)"
EXECUTOR: local
REVIEWER: none
---

> Read AGENTS.md at the root of each repo before any change.
> **Local execution:** when the delivery check passes, mark S-F2 🟢 local in `webtyp/docs/SECRETS_MASTER_PLAN.md`
> and stop. Never push, tag or publish. Never `git stash`, `git reset`, `git restore` or `git checkout -- <file>`.
> Never pause to ask: a failure this plan did not cause goes to that master's «Bloqueos».
> **Before Stage 5 the owner creates the repo** (the only remote action of this wave):
> `gonew columncipher "Seals the fields marked EncryptedOnDevice in a storage.Conn" --owner webtyp`
> in `~/Dev/Project/webtyp`. If `webtyp/columncipher` does not exist when Stage 5 starts, stop there and write it in
> «Bloqueos».

# EncryptedOnDevice + columncipher (SECRETS S-F2)

Master: `webtyp/docs/SECRETS_MASTER_PLAN.md` (S1–S4). Before: S-F1 (`keyring/docs/PLAN_SEALER.md`,
`browser.Sealer`). Repos, in this order: `model`, `definitionc`, `definitioncheck`, `outbox`, `columncipher` (each later
one gains `replace` lines to the earlier ones it imports, then `go mod tidy`). Next: S-F3 = F5b of OFFLINE_FIRST
(`appkit` wraps the device database, `clinical_encounter` marks its fields, the key is destroyed at sign-out and each
new day **only when that person has nothing left in the queue**: the queue is sealed by this plan and is not a cache).

## Why

- S3 / OFFLINE_FIRST D30: the module that owns a field says it is sensitive, once, in its definition:
  `DB: &model.FieldDB{EncryptedOnDevice: true}`. Nobody else keeps a list.
- S4: a device's copy of those fields is sealed with the person's non-extractable key (`keyring/browser.Sealer`); the
  server keeps them readable (S1: the clinic always reads and hands over the record, Ley 20.584 art. 13).
- The seal happens **under** `orm`, in a `storage.Conn` decorator, like `changelog`: every module, `dbsync` and
  `outbox` write through it without knowing. A decorator sees the schema in `Compile(q, m)` and every value a write
  carries in `q.Values` (aligned with `q.Columns`; `orm/db.go` builds them, `indexdb` and `storage/mem` store exactly
  those, `indexdb/execute.go:79`).
- Three leaks closed on the way: (1) `text_search` would copy the plain text into a searchable column, so
  `model.TextSearchFields` skips these fields; (2) a query that filters or sorts by a sealed field would silently match
  nothing (each seal uses a random nonce), so the decorator refuses it; (3) the offline queue keeps each pending write
  in `outbox_mutation.payload` in plain bytes, so that field is marked too.

## Design gate

1. **Prior art:** MongoDB Client-Side Field Level Encryption and Google Tink's deterministic/non-deterministic AEAD (a
   marked field is encrypted by the driver, the app code does not change; random encryption forbids equality queries);
   in this ecosystem `changelog.Log` (a `storage.Conn` decorator that tags its plans) and `FieldDB.Revision` (a column
   flag read by the stack).
2. **Novice-name test:** `model.FieldDB{EncryptedOnDevice: true}`, `f.IsEncryptedOnDevice()`,
   `columncipher.Wrap(conn, sealer)`, `columncipher.Sealer`.
3. **Complexity ledger:** `model` +1 field, +1 method; `definitionc` +1 parsed key; `definitioncheck` +1 check, +4
   errors; `outbox` 1 field marked; new repo `columncipher`: 1 interface, 1 func, 4 errors.
4. **Where it belongs:** the flag in `model` (a fact of the field); sealing in its own repo under `storage`
   (one concern: the shape of stored values), never in `indexdb` (S2, and it would not serve another engine).
5. **What it deletes:** nothing.

## Tools

```bash
go install webtyp.com/devflow/cmd/gotest@latest
go install webtyp.com/lang/cmd/langc@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```

`definitionc` from the local tree after Stage 2 (`go install ./cmd/definitionc` in `webtyp/definitionc`).

## APIs used (read in the local tree)

| Symbol | Signature / fact | File |
|---|---|---|
| `storage.Conn` | `interface { Executor; Compiler }` | `storage/conn.go:8` |
| `storage.Executor` | `Exec(query string, args ...any) (Result, error)`, `QueryRow(query string, args ...any) Scanner`, `Query(query string, args ...any) (Rows, error)`, `Close() error` | `storage/executor.go` |
| `storage.Compiler` | `Compile(q Query, m model.Model) (Plan, error)` | `storage/compiler.go` |
| `storage.TxExecutor` / `TxBoundExecutor` | `BeginTx() (TxBoundExecutor, error)` / `Executor + Commit() error + Rollback() error` | `storage/tx.go` |
| `storage.Plan` | `struct { Mode Action; Query string; Args []any }` | `storage/execution_plan.go` |
| `storage.Query` | `Action, Table, Columns []string, Values []any, Conditions []Condition, OrderBy []Order, GroupBy, Limit, Offset` | `storage/query.go:31` |
| `storage.Condition.Field()` / `storage.Order.Column()` | `string` | `storage/conditions.go`, `storage/query.go` |
| `storage.ActionCreate/ReadOne/Update/Delete/ReadAll` | `Action` constants | `storage/query.go:7` |
| `storage/mem.New` | `func New() storage.Conn` (implements `BeginTx`) | `storage/mem/mem.go` |
| `model.TextSearchFields` | `func TextSearchFields(schema []Field) []int` | `model/text_search.go:28` |
| `base64.Encode` / `Decode` | `func Encode(src []byte) string` / `func Decode(s string) ([]byte, error)` | `webtyp/base64` |
| `fmt.Err` | `func Err(msgs ...any) *Conv` (an `error`) | `webtyp/fmt` |
| `keyring/browser.Sealer` | `Seal(plain []byte) ([]byte, error)`, `Open(sealed []byte) ([]byte, error)` (S-F1) | `keyring/browser/sealer.go` |

If a signature differs, stop and write it in «Bloqueos»; never adapt it by guessing.

## Stage 1 — `model` (apply exactly)

`field.go`, `type FieldDB struct`, after `Revision bool` and its comment:

```go
	// EncryptedOnDevice seals the field's value in a device's database (columncipher, with the person's key): the
	// server keeps it readable, a stolen device does not. Only text or blob fields that no query filters or sorts by;
	// never the key, a unique column or a foreign key (definitioncheck). Kept out of text_search.
	//
	//	{Name: "reason", Type: input.Textarea(), DB: &model.FieldDB{EncryptedOnDevice: true}}
	EncryptedOnDevice bool
```

after `IsRevision`:

```go
// IsEncryptedOnDevice returns true if the field is sealed in a device's database (FieldDB.EncryptedOnDevice).
func (f Field) IsEncryptedOnDevice() bool { return f.DB != nil && f.DB.EncryptedOnDevice }
```

`text_search.go`, `TextSearchFields`: `if f.IsPK() || f.ServerOnly {` → `if f.IsPK() || f.ServerOnly ||
f.IsEncryptedOnDevice() {`, and its doc comment adds «and fields encrypted on the device (their text must not reach a
searchable column)».

Tests in a new `tests/field_encrypted_test.go` (`package model_test`; `searchKind` is the searchable kind already
declared in `tests/text_search_test.go`, same package):

```go
func TestField_EncryptedOnDeviceIsReported(t *testing.T) {
	f := model.Field{Name: "reason", Type: model.Text(), DB: &model.FieldDB{EncryptedOnDevice: true}}
	if !f.IsEncryptedOnDevice() || (model.Field{Name: "x", Type: model.Text()}).IsEncryptedOnDevice() {
		t.Fatal("IsEncryptedOnDevice must follow FieldDB.EncryptedOnDevice, and be false without DB")
	}
}

func TestTextSearch_SkipsFieldsEncryptedOnDevice(t *testing.T) {
	schema := []model.Field{
		{Name: "id", Type: searchKind{model.Text()}, DB: &model.FieldDB{PK: true}},
		{Name: "name", Type: searchKind{model.Text()}},
		{Name: "reason", Type: searchKind{model.Text()}, DB: &model.FieldDB{EncryptedOnDevice: true}},
	}
	got := model.TextSearchFields(schema)
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("TextSearchFields = %v, want [1] (name only)", got)
	}
}
```

`docs/TESTS.md`: two rows. `README.md`: one line for `EncryptedOnDevice`
beside `Revision`. `gotest` in `model/` ✅.

## Stage 2 — `definitionc` (apply exactly)

- `generator.go`, `FieldInfo`: after `Revision bool …` add
  `EncryptedOnDevice bool // model.FieldDB.EncryptedOnDevice: sealed in a device's database`;
  in the conversion at ~line 256 add `EncryptedOnDevice: f.EncryptedOnDevice,` to the `model.FieldDB` literal.
- `parse_definition.go`, the `FieldDB` key switch (~line 404), after `case "Revision":`:
  ```go
  		case "EncryptedOnDevice":
  			fi.EncryptedOnDevice = exprToBool(kv.Value)
  ```
- `generate.go` ~line 153: the condition becomes `(f.PK || f.Unique || f.AutoInc || f.Revision || f.EncryptedOnDevice)`
  and after the `Revision: true` part:
  ```go
  					if f.EncryptedOnDevice {
  						parts = append(parts, "EncryptedOnDevice: true")
  					}
  ```
  ~line 552: same condition, and the literal gains `EncryptedOnDevice: f.EncryptedOnDevice`.

Test in `tests/revision_test.go`'s style, new `tests/encrypted_on_device_test.go`: a definition with a field
`{Name: "secret_note", Type: model.Text(), DB: &model.FieldDB{EncryptedOnDevice: true}}` **and** a field excluded from
the schema (so definitionc writes the `_schema` literal; copy how `revision_test.go` forces it, or if it does not, assert
on the `Models()` result: the field's `DB.EncryptedOnDevice` is true). `docs/TESTS.md`: its row. `gotest` ✅;
`go install ./cmd/definitionc`.

## Stage 3 — `definitioncheck` (apply exactly)

`rules.go`, errors block:

```go
	errEncryptedKind   = "a field encrypted on the device must be text or blob: "
	errEncryptedKey    = "the primary key cannot be encrypted on the device (rows are found by it): "
	errEncryptedUnique = "a unique field cannot be encrypted on the device (each seal differs, so uniqueness cannot be checked): "
	errEncryptedRef    = "a foreign key cannot be encrypted on the device (rows are joined by it): "
```

`CheckRules`: `return checkRevision(def)` becomes:

```go
	if err := checkRevision(def); err != nil {
		return err
	}
	return checkEncryptedOnDevice(def)
```

and:

```go
// checkEncryptedOnDevice refuses EncryptedOnDevice on a field that is not text or blob, the key, a unique field or a
// foreign key.
func checkEncryptedOnDevice(def model.Definition) error {
	for _, f := range def.Fields {
		if !f.IsEncryptedOnDevice() {
			continue
		}
		name := def.Name + "." + f.Name
		switch {
		case f.Type.Storage() != model.FieldText && f.Type.Storage() != model.FieldBlob:
			return fmt.Err(errEncryptedKind + name)
		case f.IsPK():
			return fmt.Err(errEncryptedKey + name)
		case f.IsUnique():
			return fmt.Err(errEncryptedUnique + name)
		case f.Ref != nil:
			return fmt.Err(errEncryptedRef + name)
		}
	}
	return nil
}
```

New `tests/encrypted_test.go` (reuse `defWithFields`/`idField` of `revision_test.go`, same package):

| Test | Field | Expected |
|---|---|---|
| `TestCheckRules_EncryptedTextPasses` | `{Name: "reason", Type: model.Text(), DB: &model.FieldDB{EncryptedOnDevice: true}}` | nil |
| `TestCheckRules_EncryptedBlobPasses` | same with `model.Blob()` | nil |
| `TestCheckRules_EncryptedMustBeTextOrBlob` | `model.Int()` | error containing `patient.reason` and `text or blob` |
| `TestCheckRules_EncryptedNotTheKey` | `DB: &model.FieldDB{PK: true, EncryptedOnDevice: true}` on `id` (only field) | error containing `primary key` |
| `TestCheckRules_EncryptedNotUnique` | `DB: &model.FieldDB{Unique: true, EncryptedOnDevice: true}` | error containing `unique` |
| `TestCheckRules_EncryptedNotAForeignKey` | `Ref: &model.Definition{Name: "doctor"}` + the flag | error containing `foreign key` |

`docs/TESTS.md`: six rows. Translation stage: `langc sync .`, fill every empty value (skill `langc`), zero
untranslated, zero reuse warnings. `gotest` ✅.

## Stage 4 — `outbox`: the queued writes are sealed too

`definition.go`, the `payload` field: `{Name: "payload", Type: model.Blob(), DB: &model.FieldDB{EncryptedOnDevice: true}},`
(the queue lives on the device; on a connection without `columncipher` nothing changes). Run `definitionc` in
`outbox/`. `gotest` ✅.

## Stage 5 — `columncipher` (new repo; apply exactly)

`go.mod` requires `webtyp.com/storage`, `webtyp.com/model`, `webtyp.com/fmt`, `webtyp.com/base64` (with `replace
webtyp.com/model => ../model`), and in `tests/` also `webtyp.com/orm`. No `keyring` import: the browser's sealer is
given by the caller (S-F3), so this repo runs and is tested natively.

`AGENTS.md`: the ecosystem base block (skill `agents-md`) and «This repo: a sealed value never reaches a log or an
error message».

New `columncipher.go`:

```go
// Package columncipher seals, in a storage.Conn, the fields marked model.FieldDB.EncryptedOnDevice: a write stores
// them sealed by a Sealer, a read opens them. Everything above (orm, crud, dbsync, outbox) is unchanged.
package columncipher

import (
	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/storage"
)

// Sealer encrypts and decrypts one value. On a device it is the person's keyring/browser.Sealer.
type Sealer interface {
	Seal(plain []byte) ([]byte, error)
	Open(sealed []byte) ([]byte, error)
}

const (
	errNoConn      = "columncipher: Wrap needs the storage.Conn to seal"
	errNoSealer    = "columncipher: Wrap needs a Sealer (on a device, keyring/browser.OpenSealer)"
	errCondition   = "columncipher: a query cannot filter or sort by a field encrypted on the device: "
	errPlainValue  = "columncipher: a field encrypted on the device holds a value that was never sealed: "
	errKind        = "columncipher: only text or blob fields can be encrypted on the device: "
	sealedPrefix   = "cc1." // version mark of every sealed value; a value without it was never sealed
)

// Wrap returns inner with the fields marked EncryptedOnDevice sealed by s. When inner has transactions
// (storage.TxExecutor), so does the result.
//
//	local, err := columncipher.Wrap(idb, sealer) // idb from indexdb.New, sealer from keyring/browser.OpenSealer
func Wrap(inner storage.Conn, s Sealer) (storage.Conn, error) {
	if inner == nil {
		return nil, fmt.Err(errNoConn)
	}
	if s == nil {
		return nil, fmt.Err(errNoSealer)
	}
	c := &conn{inner: inner, sealer: s}
	if tx, ok := inner.(storage.TxExecutor); ok {
		return &txConn{conn: c, begin: tx}, nil
	}
	return c, nil
}

type conn struct {
	inner  storage.Conn
	sealer Sealer
}

type txConn struct {
	*conn
	begin storage.TxExecutor
}

// sealedRead is what Compile puts in Plan.Args of a read that returns sealed fields: the engine's own plan and the
// positions of those fields among the columns read. Exec, Query and QueryRow unwrap it.
type sealedRead struct {
	inner storage.Plan
	at    []int
}

func (c *conn) Compile(q storage.Query, m model.Model) (storage.Plan, error) {
	if m == nil {
		return c.inner.Compile(q, m)
	}
	schema := m.Schema()
	if col := sealedFilter(q, schema); col != "" {
		return storage.Plan{}, fmt.Err(errCondition + col)
	}
	switch q.Action {
	case storage.ActionCreate, storage.ActionUpdate:
		sealed, err := c.sealValues(q, schema)
		if err != nil {
			return storage.Plan{}, err
		}
		return c.inner.Compile(sealed, m)
	case storage.ActionReadOne, storage.ActionReadAll:
		plan, err := c.inner.Compile(q, m)
		at := sealedPositions(readColumns(q, schema), schema)
		if err != nil || len(at) == 0 {
			return plan, err
		}
		return storage.Plan{Mode: plan.Mode, Query: plan.Query, Args: []any{&sealedRead{inner: plan, at: at}}}, nil
	}
	return c.inner.Compile(q, m)
}

func (c *conn) Exec(query string, args ...any) (storage.Result, error) { return c.inner.Exec(query, args...) }
func (c *conn) Close() error                                           { return c.inner.Close() }

func (c *conn) QueryRow(query string, args ...any) storage.Scanner {
	if r, ok := asSealedRead(args); ok {
		return &openScanner{inner: c.inner.QueryRow(r.inner.Query, r.inner.Args...), sealer: c.sealer, at: r.at}
	}
	return c.inner.QueryRow(query, args...)
}

func (c *conn) Query(query string, args ...any) (storage.Rows, error) {
	if r, ok := asSealedRead(args); ok {
		rows, err := c.inner.Query(r.inner.Query, r.inner.Args...)
		if err != nil {
			return nil, err
		}
		return &openRows{Rows: rows, sealer: c.sealer, at: r.at}, nil
	}
	return c.inner.Query(query, args...)
}

func (t *txConn) BeginTx() (storage.TxBoundExecutor, error) {
	tx, err := t.begin.BeginTx()
	if err != nil {
		return nil, err
	}
	return &boundTx{inner: tx, sealer: t.sealer}, nil
}

// boundTx runs the plans this conn compiled inside one transaction of the engine.
type boundTx struct {
	inner  storage.TxBoundExecutor
	sealer Sealer
}

func (b *boundTx) Exec(query string, args ...any) (storage.Result, error) { return b.inner.Exec(query, args...) }
func (b *boundTx) Close() error                                           { return b.inner.Close() }
func (b *boundTx) Commit() error                                          { return b.inner.Commit() }
func (b *boundTx) Rollback() error                                        { return b.inner.Rollback() }

func (b *boundTx) QueryRow(query string, args ...any) storage.Scanner {
	if r, ok := asSealedRead(args); ok {
		return &openScanner{inner: b.inner.QueryRow(r.inner.Query, r.inner.Args...), sealer: b.sealer, at: r.at}
	}
	return b.inner.QueryRow(query, args...)
}

func (b *boundTx) Query(query string, args ...any) (storage.Rows, error) {
	if r, ok := asSealedRead(args); ok {
		rows, err := b.inner.Query(r.inner.Query, r.inner.Args...)
		if err != nil {
			return nil, err
		}
		return &openRows{Rows: rows, sealer: b.sealer, at: r.at}, nil
	}
	return b.inner.Query(query, args...)
}

func asSealedRead(args []any) (*sealedRead, bool) {
	if len(args) != 1 {
		return nil, false
	}
	r, ok := args[0].(*sealedRead)
	return r, ok
}
```

New `values.go`:

```go
package columncipher

import (
	"bytes"
	"strings"

	"webtyp.com/base64"
	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/storage"
)

// sealValues returns q with the values of its sealed columns sealed; q.Values itself is never modified. An empty value
// stays empty (nothing to hide, and a row's empty fields stay readable as empty).
func (c *conn) sealValues(q storage.Query, schema []model.Field) (storage.Query, error) {
	out := q
	out.Values = append([]any(nil), q.Values...)
	for i, col := range q.Columns {
		if i >= len(out.Values) || !isSealed(schema, col) {
			continue
		}
		switch v := out.Values[i].(type) {
		case string:
			if v == "" {
				continue
			}
			sealed, err := c.sealer.Seal([]byte(v))
			if err != nil {
				return q, err
			}
			out.Values[i] = sealedPrefix + base64.Encode(sealed)
		case []byte:
			if len(v) == 0 {
				continue
			}
			sealed, err := c.sealer.Seal(v)
			if err != nil {
				return q, err
			}
			out.Values[i] = append([]byte(sealedPrefix), sealed...)
		default:
			return q, fmt.Err(errKind + col)
		}
	}
	return out, nil
}

// openAt opens, in place, the destinations at the sealed positions of one scanned row.
func openAt(s Sealer, dest []any, at []int) error {
	for _, i := range at {
		if i >= len(dest) {
			continue
		}
		switch p := dest[i].(type) {
		case *string:
			if *p == "" {
				continue
			}
			if !strings.HasPrefix(*p, sealedPrefix) {
				return fmt.Err(errPlainValue + fmt.Convert(i).String())
			}
			sealed, err := base64.Decode((*p)[len(sealedPrefix):])
			if err != nil {
				return err
			}
			plain, err := s.Open(sealed)
			if err != nil {
				return err
			}
			*p = string(plain)
		case *[]byte:
			if len(*p) == 0 {
				continue
			}
			if !bytes.HasPrefix(*p, []byte(sealedPrefix)) {
				return fmt.Err(errPlainValue + fmt.Convert(i).String())
			}
			plain, err := s.Open((*p)[len(sealedPrefix):])
			if err != nil {
				return err
			}
			*p = plain
		default:
			return fmt.Err(errKind + fmt.Convert(i).String())
		}
	}
	return nil
}

type openScanner struct {
	inner  storage.Scanner
	sealer Sealer
	at     []int
}

func (o *openScanner) Scan(dest ...any) error {
	if err := o.inner.Scan(dest...); err != nil {
		return err
	}
	return openAt(o.sealer, dest, o.at)
}

type openRows struct {
	storage.Rows
	sealer Sealer
	at     []int
}

func (o *openRows) Scan(dest ...any) error {
	if err := o.Rows.Scan(dest...); err != nil {
		return err
	}
	return openAt(o.sealer, dest, o.at)
}

// isSealed tells whether col is a field of schema marked EncryptedOnDevice.
func isSealed(schema []model.Field, col string) bool {
	for _, f := range schema {
		if f.Name == col {
			return f.IsEncryptedOnDevice()
		}
	}
	return false
}

// readColumns is what a read returns, in order: the columns it names, or the whole schema when it names none.
func readColumns(q storage.Query, schema []model.Field) []string {
	if len(q.Columns) > 0 {
		return q.Columns
	}
	cols := make([]string, len(schema))
	for i, f := range schema {
		cols[i] = f.Name
	}
	return cols
}

// sealedPositions are the indexes of cols that are sealed fields.
func sealedPositions(cols []string, schema []model.Field) []int {
	var at []int
	for i, col := range cols {
		if isSealed(schema, col) {
			at = append(at, i)
		}
	}
	return at
}

// sealedFilter is the first sealed field q filters or sorts by; "" when none.
func sealedFilter(q storage.Query, schema []model.Field) string {
	for _, c := range q.Conditions {
		if isSealed(schema, c.Field()) {
			return c.Field()
		}
	}
	for _, o := range q.OrderBy {
		if isSealed(schema, o.Column()) {
			return o.Column()
		}
	}
	return ""
}
```

`errPlainValue` names the column index, never the value (`AGENTS.md`: a sealed or plain value never reaches an error).

**Tests** — new `tests/go.mod` module (`webtyp.com/columncipher/tests`, `replace webtyp.com/columncipher => ../`,
`replace webtyp.com/model => ../../model`, requires `orm`, `storage`), `tests/columncipher_test.go`:

```go
package tests

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"webtyp.com/columncipher"
	"webtyp.com/model"
	"webtyp.com/orm"
	"webtyp.com/storage/mem"
)

// reverseSealer is the test's Sealer: it marks and reverses the bytes, so a sealed value is recognisable and
// reversible, and a value it did not seal fails to open. The real one is keyring/browser.Sealer (tested there).
type reverseSealer struct{}

const sealMark = "SEALED:"

func (reverseSealer) Seal(p []byte) ([]byte, error) {
	out := []byte(sealMark)
	for i := len(p) - 1; i >= 0; i-- {
		out = append(out, p[i])
	}
	return out, nil
}

func (reverseSealer) Open(s []byte) ([]byte, error) {
	if !bytes.HasPrefix(s, []byte(sealMark)) {
		return nil, errors.New("not sealed by reverseSealer")
	}
	s = s[len(sealMark):]
	out := make([]byte, 0, len(s))
	for i := len(s) - 1; i >= 0; i-- {
		out = append(out, s[i])
	}
	return out, nil
}

// note is a table with one sealed text, one sealed blob and one plain field.
type note struct {
	ID, Doctor, Reason string
	Photo              []byte
}

var noteSchema = []model.Field{
	{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
	{Name: "doctor", Type: model.Text()},
	{Name: "reason", Type: model.Text(), DB: &model.FieldDB{EncryptedOnDevice: true}},
	{Name: "photo", Type: model.Blob(), DB: &model.FieldDB{EncryptedOnDevice: true}},
}

func (n *note) ModelName() string           { return "note" }
func (n *note) Schema() []model.Field       { return noteSchema }
func (n *note) Pointers() []any             { return []any{&n.ID, &n.Doctor, &n.Reason, &n.Photo} }
func (n *note) IsNil() bool                 { return n == nil }
func (n *note) EncodeFields(model.FieldWriter) {}
func (n *note) DecodeFields(model.FieldReader) {}

func open(t *testing.T) (raw, sealed *orm.DB) {
	t.Helper()
	engine := mem.New()
	conn, err := columncipher.Wrap(engine, reverseSealer{})
	if err != nil {
		t.Fatal(err)
	}
	return orm.New(engine), orm.New(conn)
}

// A sealed field is stored sealed and read back plain; a plain field is untouched.
func TestWrap_SealsMarkedFieldsOnly(t *testing.T) {
	raw, db := open(t)
	if err := db.Create(&note{ID: "n1", Doctor: "d1", Reason: "dolor lumbar", Photo: []byte{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	stored := &note{}
	if err := raw.Query(stored).Where("id").Eq("n1").ReadOne(); err != nil {
		t.Fatal(err)
	}
	if stored.Doctor != "d1" || strings.Contains(stored.Reason, "dolor") || !strings.HasPrefix(stored.Reason, "cc1.") ||
		bytes.Equal(stored.Photo, []byte{1, 2, 3}) {
		t.Fatalf("stored = %+v: doctor plain, reason and photo sealed", stored)
	}
	got := &note{}
	if err := db.Query(got).Where("id").Eq("n1").ReadOne(); err != nil {
		t.Fatal(err)
	}
	if got.Reason != "dolor lumbar" || !bytes.Equal(got.Photo, []byte{1, 2, 3}) {
		t.Fatalf("read = %+v, want the plain values back", got)
	}
}

// Filtering by a sealed field is refused: each seal differs, so it would silently match nothing.
func TestWrap_RefusesAFilterOnASealedField(t *testing.T) {
	_, db := open(t)
	err := db.Query(&note{}).Where("reason").Eq("dolor lumbar").ReadOne()
	if err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("filter on a sealed field = %v, want an error naming reason", err)
	}
}
```

and, same file, with exact values:

| Test | Setup → call | Expected |
|---|---|---|
| `TestWrap_ReadAllOpensEveryRow` | create `n1` and `n2` with reasons `"a"`, `"b"`; `db.Query(&note{}).ReadAll(…)` | reasons `"a"`, `"b"` |
| `TestWrap_UpdateFieldsSeals` | create `n1`; `db.UpdateFields(&note{ID: "n1", Reason: "nuevo"}, …"reason")` (the `orm` call `crud` uses; read its signature in `orm/db.go`); raw read | raw reason starts with `cc1.`, sealed read `"nuevo"` |
| `TestWrap_EmptyStaysEmpty` | create `n1` with `Reason: ""`; raw read | raw reason `""` |
| `TestWrap_PlainValueIsAnError` | `raw.Create(&note{ID: "n1", Reason: "texto plano"})`; sealed read | error containing `never sealed` and not containing `texto plano` |
| `TestWrap_TransactionsSealToo` | `db.Tx(func(tx *orm.DB) error { return tx.Create(&note{ID: "n1", Reason: "x"}) })`; raw read | raw reason starts with `cc1.` |
| `TestWrap_NeedsConnAndSealer` | `Wrap(nil, reverseSealer{})`, `Wrap(mem.New(), nil)` | both errors |

`docs/TESTS.md`: one row per test. `README.md` (template of skill `documentation`, ≤150 lines): Why (a stolen device
must not show the clinical text; the server keeps it readable, S1), Before you start (`model.FieldDB{EncryptedOnDevice:
true}`, a `Sealer`), Step by step (`Wrap(indexdb conn, keyring/browser sealer)`; what is refused: filtering or sorting by
a sealed field, a value never sealed), Documentation map. `docs/ARCHITECTURE.md`: the plan tagging (like `changelog`),
the `cc1.` mark, why random encryption forbids filters. `langc sync .`, every value filled, zero warnings.
Add `columncipher` to skill `framework-map` (row «database») and to skill `isomorphic-libraries` where the
`storage.Conn` decorators are listed (if they are), then the devskills sync (skill `devskills`).

`gotest` in `columncipher/` ✅ (it runs `tests/`).

## Stages

| # | Repo | Result |
|---|---|---|
| 1 | `model` | `FieldDB.EncryptedOnDevice`, `IsEncryptedOnDevice`, kept out of `text_search` |
| 2 | `definitionc` | parses and writes the flag |
| 3 | `definitioncheck` | refuses it on non-text/blob, key, unique, foreign key |
| 4 | `outbox` | the queued payload is marked |
| 5 | `columncipher` (new) | `Wrap`: seals on write, opens on read, refuses filters; tests over `storage/mem` |

## Delivery check

```bash
gotest     # in model/, definitionc/, definitioncheck/, outbox/, columncipher/ ✅
grep -rn "webtyp.com/keyring\|webtyp.com/indexdb" --include=*.go columncipher | grep -v /tests/   # → empty
grep -n "EncryptedOnDevice: true" outbox/definition.go                                            # → 1 line
```
