package database

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// SchemaPass is the single row (ID 1) that lets a boot skip the schema pass
// (AutoMigrate over every model, ~1,900 statements). A row means: a full pass
// with this code, on a database in exactly this state, finished and changed
// nothing. Only a pass that would repeat that no-op is skipped; any
// difference, missing row or read error runs the full pass.
//
// To force a full pass on the next boot: DELETE FROM schema_passes;
type SchemaPass struct {
	ID        uint `gorm:"primaryKey;autoIncrement:false"`
	Code      string
	Catalog   string
	Executed  string
	CreatedAt time.Time
}

func (SchemaPass) TableName() string { return "schema_passes" }

// readBuildInfo is replaced in tests: a test binary lists no modules.
var readBuildInfo = debug.ReadBuildInfo

// liveSchemaSQL reads, in one statement, everything AutoMigrate looks at in the
// live schema (tables, columns, defaults, comments, indexes with their
// validity, constraints) and the recorded code migrations. schema_passes is
// left out: creating it must not count as a change made by the pass.
var liveSchemaSQL = map[string]string{
	"postgres": `
WITH t AS (
  SELECT c.oid, c.relname FROM pg_class c
  WHERE c.relnamespace = (SELECT oid FROM pg_namespace WHERE nspname = current_schema())
    AND c.relkind IN ('r', 'p') AND c.relname <> 'schema_passes'
), lines AS (
  SELECT concat_ws(' ', 'table', relname) AS line FROM t
  UNION ALL
  SELECT concat_ws(' ', 'column', t.relname, a.attnum, a.attname, format_type(a.atttypid, a.atttypmod),
    a.attnotnull, a.attidentity::text, a.attgenerated::text, a.attcollation,
    'default', pg_get_expr(d.adbin, d.adrelid), 'comment', col_description(t.oid, a.attnum))
  FROM t JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum > 0 AND NOT a.attisdropped
  LEFT JOIN pg_attrdef d ON d.adrelid = t.oid AND d.adnum = a.attnum
  UNION ALL
  SELECT concat_ws(' ', 'index', pg_get_indexdef(i.indexrelid), i.indisvalid, i.indisready)
  FROM t JOIN pg_index i ON i.indrelid = t.oid
  UNION ALL
  SELECT concat_ws(' ', 'constraint', t.relname, k.conname, pg_get_constraintdef(k.oid), k.convalidated)
  FROM t JOIN pg_constraint k ON k.conrelid = t.oid
  UNION ALL
  SELECT concat_ws(' ', 'server', current_setting('server_version_num'))
)
SELECT
  (SELECT encode(sha256(convert_to(string_agg(line, E'\n' ORDER BY line COLLATE "C"), 'UTF8')), 'hex') FROM lines) AS catalog,
  (SELECT string_agg(id, ',' ORDER BY id COLLATE "C") FROM db_executes) AS executed`,
	// Only tests run on SQLite.
	"sqlite": `
SELECT
  (SELECT group_concat(line, char(10)) FROM (
    SELECT type || ' ' || name || ' ' || coalesce(sql, '') AS line FROM sqlite_master
    WHERE tbl_name <> 'schema_passes' ORDER BY type, name)) AS catalog,
  (SELECT group_concat(id) FROM (SELECT id FROM db_executes ORDER BY id)) AS executed`,
}

// liveSchema returns the current state of the database, as the Catalog and
// Executed of a SchemaPass.
func liveSchema(db *gorm.DB) (SchemaPass, error) {
	var live SchemaPass
	query, ok := liveSchemaSQL[db.Name()]
	if !ok {
		return live, fmt.Errorf("no catalog query for %s", db.Name())
	}
	if err := quiet(db).Raw(query).Scan(&live).Error; err != nil {
		return SchemaPass{}, err
	}
	if live.Catalog == "" || live.Executed == "" {
		return SchemaPass{}, errors.New("empty database")
	}
	live.Catalog, live.Executed = digest(live.Catalog), digest(live.Executed)
	return live, nil
}

// codeFingerprint hashes what the code wants from the database: every table
// AutoMigrate would visit for these models (including the join tables and
// related models it adds by itself) with the DDL GORM builds for it, the
// versions of GORM and its driver, and the code migration IDs.
//
// It errs on the side of changing: field tags and Go types are hashed as
// written, even when they don't alter the DDL.
func codeFingerprint(db *gorm.DB, models []any) (string, error) {
	migrator, ok := db.Migrator().(interface {
		ReorderModels(values []any, autoAdd bool) []any
		FullDataTypeOf(*schema.Field) clause.Expr
	})
	if !ok {
		return "", fmt.Errorf("unexpected migrator %T", db.Migrator())
	}

	lines := []string{fmt.Sprintf("dialect %s %T fk=%t rel=%t", db.Name(), db.Dialector,
		!db.DisableForeignKeyConstraintWhenMigrating, !db.IgnoreRelationshipsWhenMigrating)}
	add := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }

	build, ok := readBuildInfo()
	if !ok {
		return "", errors.New("no build information")
	}
	for _, dep := range build.Deps {
		if strings.HasPrefix(dep.Path, "gorm.io/") || strings.HasPrefix(dep.Path, "github.com/jackc/") {
			if dep.Replace != nil {
				dep = dep.Replace
			}
			add("module %s %s %s", dep.Path, dep.Version, dep.Sum)
		}
	}
	for id := range GlobalDBMap {
		add("migration %s", id)
	}

	for _, model := range migrator.ReorderModels(models, true) {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(model); err != nil {
			return "", err
		}
		s := stmt.Schema
		add("table %q", s.Table)
		for _, f := range s.Fields {
			ddl := ""
			if f.DBName != "" {
				ddl = migrator.FullDataTypeOf(f).SQL
			}
			add("field %q %q %q ddl=%q type=%s size=%d precision=%d scale=%d pk=%t auto=%t unique=%t comment=%q ignore=%t tag=%q settings=%q",
				s.Table, f.Name, f.DBName, ddl, f.FieldType, f.Size, f.Precision, f.Scale, f.PrimaryKey,
				f.AutoIncrement, f.Unique, f.Comment, f.IgnoreMigration, f.Tag.Get("gorm"), f.TagSettings)
		}
		for _, idx := range s.ParseIndexes() {
			columns := ""
			for _, c := range idx.Fields {
				columns += fmt.Sprintf("(%q %q %q %q %d)", c.DBName, c.Expression, c.Sort, c.Collate, c.Length)
			}
			add("index %q %q %q %q %q %q %s", s.Table, idx.Name, idx.Class, idx.Type, idx.Where, idx.Option, columns)
		}
		for _, chk := range s.ParseCheckConstraints() {
			add("check %q %q %q", s.Table, chk.Name, chk.Constraint)
		}
		for _, uni := range s.ParseUniqueConstraints() {
			add("unique %q %q %q", s.Table, uni.Name, uni.Field.DBName)
		}
		for _, rel := range s.Relationships.Relations {
			if constraint := rel.ParseConstraint(); constraint != nil {
				sql, vars := constraint.Build()
				add("foreign key %q %q %q", constraint.Schema.Table, sql, fmt.Sprint(vars...))
			}
		}
	}
	// GORM keeps constraints and relations in maps: their order is random.
	sort.Strings(lines)
	return digest(strings.Join(lines, "\n")), nil
}

func lastSchemaPass(db *gorm.DB) (SchemaPass, error) {
	var last SchemaPass
	err := quiet(db).First(&last, 1).Error
	return last, err
}

func saveSchemaPass(db *gorm.DB, pass SchemaPass) error {
	pass.ID, pass.CreatedAt = 1, time.Now()
	return db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&pass).Error
}

// quiet silences the SQL log for reads that are expected to fail (a new
// database has no tables yet): the failure is handled, not an error.
func quiet(db *gorm.DB) *gorm.DB {
	return db.Session(&gorm.Session{Logger: logger.Discard})
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
