package database

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"pengi-med-saas/core/audit"
)

type DBExecute struct {
	ID      string                  `gorm:"primaryKey"`
	Execute func(db *gorm.DB) error `gorm:"-"`
}

type DBMap map[string]DBExecute

var GlobalDBMap = make(DBMap)

// Baseline seeds a fresh database (no code migration recorded yet) with the
// reference data in its current shape. The code migrations were written
// against the schema of their day, but AutoMigrate builds today's, so they
// can't replay from scratch: on a fresh database ExecuteAll runs Baseline
// instead and records every migration as executed. Set by the migrations
// package; nil runs the migrations one by one.
var Baseline func(db *gorm.DB) error

func NewDBMap() DBMap {
	return make(DBMap)
}

// ParseFileName splits a migration ID "DBYYYYMMDD_N" into its date
// (YYYYMMDD) and sequence number, the order the migrations run in. A suffix
// that isn't a number (DB20260304_BACKOFFICE_USERS) counts as 0.
func ParseFileName(s string) (int, int) {
	parts := strings.Split(s[2:], "_")
	date, _ := strconv.Atoi(parts[0])
	id, _ := strconv.Atoi(parts[1])
	return date, id
}

func GetDB(c *gin.Context) *gorm.DB {
	return c.MustGet("db").(*gorm.DB)
}

// MigrateDB brings the schema to what dst declares (AutoMigrate) and runs the
// pending code migrations. It does nothing when the last full pass already did
// nothing with this same code on this same database: see SchemaPass.
func MigrateDB(db *gorm.DB, dst ...any) error {
	fmt.Println("Starting Database migration...")

	// Standalone core models. Everything AutoMigrate has to see goes in dst, so
	// that codeFingerprint sees it too.
	dst = append(slices.Clone(dst), audit.AuditLog{}, SchemaPass{})

	code, codeErr := codeFingerprint(db, dst)
	before, beforeErr := liveSchema(db)
	known := codeErr == nil && beforeErr == nil
	if known {
		last, err := lastSchemaPass(db)
		if err == nil && last.Code == code && last.Catalog == before.Catalog && last.Executed == before.Executed {
			fmt.Println("⏭️ Models, migrations and database unchanged since the last full pass, skipping AutoMigrate.")
			return nil
		}
	}

	if err := db.AutoMigrate(dst...); err != nil {
		return fmt.Errorf("failed to auto-migrate Database: %w", err)
	}

	if err := ExecuteAll(db); err != nil {
		return fmt.Errorf("Database migration failed: %w", err)
	}

	// Record the pass only if it left the schema as it found it. After one that
	// changed something (ours, another instance's or a person's change made
	// meanwhile) the next boot runs in full again and confirms it.
	if known {
		if after, err := liveSchema(db); err == nil && after.Catalog == before.Catalog {
			after.Code = code
			if err := saveSchemaPass(db, after); err != nil {
				fmt.Printf("⚠️ Could not record the schema pass, the next boot runs it again: %v\n", err)
			}
		}
	}
	fmt.Println("Database migration completed successfully.")
	return nil
}

func ExecuteAll(db *gorm.DB) error {
	fmt.Println("🚀 Executing all Database migrations...")
	var DBList []DBExecute
	if err := db.Find(&DBList).Error; err != nil {
		return fmt.Errorf("failed to retrieve Database list: %w", err)
	}

	if len(DBList) == 0 && Baseline != nil {
		return executeBaseline(db)
	}

	localDBMap := NewDBMap()
	for _, db := range DBList {
		localDBMap[db.ID] = db
	}

	if len(localDBMap) == len(GlobalDBMap) {
		fmt.Println("✅ All Database migrations already executed, skipping...")
		localDBMap = nil
		return nil
	}

	dbKeys := make([]string, 0, len(GlobalDBMap))
	for key := range GlobalDBMap {
		dbKeys = append(dbKeys, key)
	}

	sort.Slice(dbKeys, func(i, j int) bool {
		// Extraer la parte de la fecha y el ID
		dateI, idI := ParseFileName(dbKeys[i])
		dateJ, idJ := ParseFileName(dbKeys[j])

		// Comparar fechas primero
		if dateI != dateJ {
			return dateI < dateJ
		}
		// Si las fechas son iguales, comparar por ID
		return idI < idJ
	})

	if err := db.Transaction(func(tx *gorm.DB) error {
		for _, key := range dbKeys {
			if _, exists := localDBMap[key]; exists {
				fmt.Printf("⏭️ Database Migration ID %s already executed, skipping...\n", key)
				continue
			}

			dvx := GlobalDBMap[key]
			if err := dvx.Execute(tx); err != nil {
				return fmt.Errorf("❌ failed to execute Database Migration %s: %w", key, err)
			}

			if err := tx.Create(&dvx).Error; err != nil {
				return fmt.Errorf("❌ failed to record Database Migration %s execution: %w", key, err)
			}
			fmt.Printf("✅ Database Migration %s executed successfully.\n", key)
		}
		return nil
	}); err != nil {
		return fmt.Errorf("❌ transaction failed: %w", err)
	}

	fmt.Println("✅ All Database migrations executed successfully.")

	return nil
}

// executeBaseline seeds a fresh database and records every code migration as
// executed, in one transaction.
func executeBaseline(db *gorm.DB) error {
	fmt.Println("🌱 Fresh database: seeding the baseline instead of replaying the migrations...")
	return db.Transaction(func(tx *gorm.DB) error {
		if err := Baseline(tx); err != nil {
			return fmt.Errorf("❌ failed to seed the baseline: %w", err)
		}
		executed := make([]DBExecute, 0, len(GlobalDBMap))
		for id := range GlobalDBMap {
			executed = append(executed, DBExecute{ID: id})
		}
		if err := tx.CreateInBatches(executed, 100).Error; err != nil {
			return fmt.Errorf("❌ failed to record the migrations as executed: %w", err)
		}
		fmt.Printf("✅ Baseline seeded; %d migrations recorded as executed.\n", len(executed))
		return nil
	})
}
