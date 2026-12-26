package database

import (
	"database/sql/driver"
	"errors"
	"runtime/debug"
	"testing"

	"pengi-med-saas/testutils"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// The most statements a boot may run when nothing changed: the live schema,
// the recorded pass and nothing else.
const skipStatements = 2

type PassItem struct {
	ID     uint
	Name   string `gorm:"size:50;index:idx_pass_items_name"`
	Code   string
	Status string `gorm:"default:open"`
}

func (PassItem) TableName() string { return "pass_items" }

// PassBox is the other end of the foreign key and join table cases. It is
// migrated in every case, so that only the relation is new. (GORM needs
// exported names to embed a model or join it.)
type PassBox struct{ ID uint }

func (PassBox) TableName() string { return "pass_boxes" }

// passMoneyType is the column type of passMoney: a type whose definition
// changes while the model that uses it stays as it was.
var passMoneyType = "varchar(30)"

type passMoney struct{ Cents int64 }

func (passMoney) GormDBDataType(*gorm.DB, *schema.Field) string { return passMoneyType }
func (m passMoney) Value() (driver.Value, error)                { return "", nil }
func (m *passMoney) Scan(any) error                             { return nil }

// Each of these is PassItem with one change AutoMigrate acts on.
type (
	passNewColumn struct {
		PassItem
		Extra string
	}
	passType struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name"`
		Code   int
		Status string `gorm:"default:open"`
	}
	passCustomType struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name"`
		Code   passMoney
		Status string `gorm:"default:open"`
	}
	passSerializer struct {
		ID     uint
		Name   string   `gorm:"size:50;index:idx_pass_items_name"`
		Code   []string `gorm:"serializer:json"`
		Status string   `gorm:"default:open"`
	}
	passSize struct {
		ID     uint
		Name   string `gorm:"size:80;index:idx_pass_items_name"`
		Code   string
		Status string `gorm:"default:open"`
	}
	passDefault struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name"`
		Code   string
		Status string `gorm:"default:closed"`
	}
	passNotNull struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name;not null"`
		Code   string
		Status string `gorm:"default:open"`
	}
	passNewIndex struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name"`
		Code   string `gorm:"index:idx_pass_items_code"`
		Status string `gorm:"default:open"`
	}
	passIndexColumns struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name,priority:1"`
		Code   string `gorm:"index:idx_pass_items_name,priority:2"`
		Status string `gorm:"default:open"`
	}
	passIndexOrder struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name,priority:2"`
		Code   string `gorm:"index:idx_pass_items_name,priority:1"`
		Status string `gorm:"default:open"`
	}
	passIndexSort struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name,sort:desc"`
		Code   string
		Status string `gorm:"default:open"`
	}
	passIndexWhere struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name,where:id > 0"`
		Code   string
		Status string `gorm:"default:open"`
	}
	passIndexUnique struct {
		ID     uint
		Name   string `gorm:"size:50;uniqueIndex:idx_pass_items_name"`
		Code   string
		Status string `gorm:"default:open"`
	}
	passIndexExpression struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name,expression:lower(name)"`
		Code   string
		Status string `gorm:"default:open"`
	}
	passUnique struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name"`
		Code   string `gorm:"unique"`
		Status string `gorm:"default:open"`
	}
	passCheck struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name;check:chk_pass_name,name <> 'x'"`
		Code   string
		Status string `gorm:"default:open"`
	}
	passForeignKey struct {
		PassItem
		BoxID *uint
		Box   *PassBox `gorm:"foreignKey:BoxID;constraint:OnDelete:CASCADE"`
	}
	passForeignKeyRule struct {
		PassItem
		BoxID *uint
		Box   *PassBox `gorm:"foreignKey:BoxID;constraint:OnDelete:SET NULL"`
	}
	PassJoinTable struct {
		ID     uint
		Name   string `gorm:"size:50;index:idx_pass_items_name"`
		Code   string
		Status string    `gorm:"default:open"`
		Boxes  []PassBox `gorm:"many2many:pass_item_boxes"`
	}
	passNewModel struct{ ID uint }
)

func (passNewColumn) TableName() string       { return "pass_items" }
func (passType) TableName() string            { return "pass_items" }
func (passCustomType) TableName() string      { return "pass_items" }
func (passSerializer) TableName() string      { return "pass_items" }
func (passSize) TableName() string            { return "pass_items" }
func (passDefault) TableName() string         { return "pass_items" }
func (passNotNull) TableName() string         { return "pass_items" }
func (passNewIndex) TableName() string        { return "pass_items" }
func (passIndexColumns) TableName() string    { return "pass_items" }
func (passIndexOrder) TableName() string      { return "pass_items" }
func (passIndexSort) TableName() string       { return "pass_items" }
func (passIndexWhere) TableName() string      { return "pass_items" }
func (passIndexUnique) TableName() string     { return "pass_items" }
func (passIndexExpression) TableName() string { return "pass_items" }
func (passUnique) TableName() string          { return "pass_items" }
func (passCheck) TableName() string           { return "pass_items" }
func (passForeignKey) TableName() string      { return "pass_items" }
func (passForeignKeyRule) TableName() string  { return "pass_items" }
func (PassJoinTable) TableName() string       { return "pass_items" }

// passDB returns a database whose next boot with models skips the schema
// pass, and a function that boots with the given models and counts statements.
func passDB(t *testing.T, models ...any) (*gorm.DB, func(models ...any) (int, error)) {
	t.Helper()
	for _, id := range []string{"DB20200101_1", "DB20200101_2"} {
		registerMigration(t, id, func(*gorm.DB) error { return nil })
	}
	db := testutils.SetupTestDB(t)
	// testutils turns foreign keys off on Postgres; production has them.
	db.DisableForeignKeyConstraintWhenMigrating = false

	statements := 0
	count := func(*gorm.DB) { statements++ }
	callbacks := db.Callback()
	for _, err := range []error{
		callbacks.Raw().Register("test:count", count), callbacks.Row().Register("test:count", count),
		callbacks.Query().Register("test:count", count), callbacks.Create().Register("test:count", count),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	boot := func(models ...any) (int, error) {
		statements = 0
		err := MigrateDB(db, models...)
		return statements, err
	}

	// Fresh database: the first pass creates the tables, the second finds
	// nothing to do and is recorded, the third boot skips.
	for i, wantSkip := range []bool{false, false, true} {
		n, err := boot(models...)
		if err != nil {
			t.Fatalf("boot %d: %v", i+1, err)
		}
		if skipped := n <= skipStatements; skipped != wantSkip {
			t.Fatalf("boot %d ran %d statements, want skipped=%t", i+1, n, wantSkip)
		}
	}
	return db, boot
}

func registerMigration(t *testing.T, id string, execute func(*gorm.DB) error) {
	GlobalDBMap[id] = DBExecute{ID: id, Execute: execute}
	t.Cleanup(func() { delete(GlobalDBMap, id) })
}

func TestMigrateDB_FullPassWhenTheCodeChanges(t *testing.T) {
	build := func(version string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Deps: []*debug.Module{{Path: "gorm.io/gorm", Version: version}}}, true
		}
	}
	item, withKey := []any{DBExecute{}, PassBox{}, PassItem{}}, []any{DBExecute{}, PassBox{}, passForeignKey{}}
	with := func(model any) []any { return []any{DBExecute{}, PassBox{}, model} }

	for _, tc := range []struct {
		name   string
		before []any
		after  []any
		change func(t *testing.T)
	}{
		{name: "new column", before: item, after: with(passNewColumn{})},
		{name: "type", before: item, after: with(passType{})},
		{name: "custom type", before: with(passCustomType{}), after: with(passCustomType{}), change: func(t *testing.T) {
			passMoneyType = "varchar(40)"
			t.Cleanup(func() { passMoneyType = "varchar(30)" })
		}},
		{name: "serializer", before: item, after: with(passSerializer{})},
		{name: "size", before: item, after: with(passSize{})},
		{name: "default", before: item, after: with(passDefault{})},
		{name: "nullability", before: item, after: with(passNotNull{})},
		{name: "new index", before: item, after: with(passNewIndex{})},
		{name: "index columns", before: item, after: with(passIndexColumns{})},
		{name: "index column order", before: with(passIndexColumns{}), after: with(passIndexOrder{})},
		{name: "index direction", before: item, after: with(passIndexSort{})},
		{name: "index predicate", before: item, after: with(passIndexWhere{})},
		{name: "index uniqueness", before: item, after: with(passIndexUnique{})},
		{name: "index expression", before: item, after: with(passIndexExpression{})},
		{name: "unique constraint", before: item, after: with(passUnique{})},
		{name: "check constraint", before: item, after: with(passCheck{})},
		{name: "foreign key", before: item, after: withKey},
		{name: "foreign key rule", before: withKey, after: with(passForeignKeyRule{})},
		{name: "join table", before: item, after: with(PassJoinTable{})},
		{name: "new model", before: item, after: append(with(PassItem{}), passNewModel{})},
		{name: "new code migration", before: item, after: item, change: func(t *testing.T) {
			registerMigration(t, "DB20200102_1", func(*gorm.DB) error { return nil })
		}},
		{name: "GORM version", before: item, after: item, change: func(*testing.T) { readBuildInfo = build("v2") }},
		{name: "unreadable build", before: item, after: item, change: func(*testing.T) {
			readBuildInfo = func() (*debug.BuildInfo, bool) { return nil, false }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() { readBuildInfo = debug.ReadBuildInfo })
			readBuildInfo = build("v1")
			_, boot := passDB(t, tc.before...)
			if tc.change != nil {
				tc.change(t)
			}
			n, err := boot(tc.after...)
			if err != nil {
				t.Fatal(err)
			}
			if n <= skipStatements {
				t.Fatalf("skipped the schema pass (%d statements)", n)
			}
		})
	}
}

func TestMigrateDB_FullPassWhenTheDatabaseChanges(t *testing.T) {
	models := []any{DBExecute{}, PassBox{}, passForeignKey{}}
	for _, tc := range []struct {
		name, only, sql string
		// repaired is what today's AutoMigrate puts back, nil when it doesn't.
		repaired func(m gorm.Migrator) bool
	}{
		{"index dropped", "", "DROP INDEX idx_pass_items_name", func(m gorm.Migrator) bool { return m.HasIndex(passForeignKey{}, "idx_pass_items_name") }},
		{"index added", "", "CREATE INDEX idx_by_hand ON pass_items (code)", nil},
		{"column dropped", "", "ALTER TABLE pass_items DROP COLUMN code", func(m gorm.Migrator) bool { return m.HasColumn(passForeignKey{}, "code") }},
		{"table dropped", "", "DROP TABLE pass_items", func(m gorm.Migrator) bool { return m.HasTable("pass_items") }},
		{"one migration to run again", "", "DELETE FROM db_executes WHERE id = 'DB20200101_2'", nil},
		{"every migration to run again (baseline)", "", "DELETE FROM db_executes", nil},
		{"forced by the operator", "", "DELETE FROM schema_passes", nil},
		{"recorded pass unreadable", "", "DROP TABLE schema_passes", func(m gorm.Migrator) bool { return m.HasTable("schema_passes") }},
		{"type changed", "postgres", "ALTER TABLE pass_items ALTER COLUMN name TYPE varchar(10)", nil},
		{"default changed", "postgres", "ALTER TABLE pass_items ALTER COLUMN status SET DEFAULT 'x'", nil},
		{"nullability changed", "postgres", "ALTER TABLE pass_items ALTER COLUMN name SET NOT NULL", nil},
		{"foreign key dropped", "postgres", "ALTER TABLE pass_items DROP CONSTRAINT fk_pass_items_box", func(m gorm.Migrator) bool { return m.HasConstraint(passForeignKey{}, "fk_pass_items_box") }},
		{"index left invalid", "postgres", "UPDATE pg_index SET indisvalid = false WHERE indexrelid = 'idx_pass_items_name'::regclass", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, boot := passDB(t, models...)
			if tc.only != "" && db.Name() != tc.only {
				t.Skipf("needs %s", tc.only)
			}
			if err := db.Exec(tc.sql).Error; err != nil {
				t.Fatal(err)
			}
			n, err := boot(models...)
			if err != nil {
				t.Fatal(err)
			}
			if n <= skipStatements {
				t.Fatalf("skipped the schema pass (%d statements)", n)
			}
			if tc.repaired != nil && !tc.repaired(db.Migrator()) {
				t.Error("the change was not repaired")
			}
		})
	}
}

// A pass is recorded only when it finished and left the schema as it found it.
func TestMigrateDB_RecordsOnlyAPassThatChangedNothing(t *testing.T) {
	models := []any{DBExecute{}, PassBox{}, PassItem{}}
	mustRun := func(t *testing.T, boot func(...any) (int, error), when string) {
		t.Helper()
		if n, err := boot(models...); err != nil || n <= skipStatements {
			t.Fatalf("%s: ran %d statements (err %v), want the full pass", when, n, err)
		}
	}

	t.Run("a migration fails", func(t *testing.T) {
		db, boot := passDB(t, models...)
		if err := db.Exec("DELETE FROM schema_passes").Error; err != nil {
			t.Fatal(err)
		}
		fail := errors.New("boom")
		registerMigration(t, "DB20200102_1", func(*gorm.DB) error { return fail })
		if _, err := boot(models...); !errors.Is(err, fail) {
			t.Fatalf("err = %v, want the migration's", err)
		}
		if _, err := lastSchemaPass(db); err == nil {
			t.Error("a failed pass was recorded")
		}
		fail = nil
		mustRun(t, boot, "after the failure")
	})

	// Another instance or a person changes the schema after AutoMigrate went
	// over it: this pass never saw that change, so it can't vouch for it.
	t.Run("the schema changes during the pass", func(t *testing.T) {
		db, boot := passDB(t, models...)
		if err := db.Exec("DELETE FROM schema_passes").Error; err != nil {
			t.Fatal(err)
		}
		registerMigration(t, "DB20200102_1", func(tx *gorm.DB) error {
			return tx.Exec("DROP INDEX idx_pass_items_name").Error
		})
		mustRun(t, boot, "the pass that is interfered with")
		mustRun(t, boot, "the next one")
		if !db.Migrator().HasIndex(PassItem{}, "idx_pass_items_name") {
			t.Error("the index was not restored")
		}
	})
}
