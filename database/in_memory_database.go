package database

import (
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-yaaf/yaaf-common/entity"
	"github.com/go-yaaf/yaaf-common/logger"
	"github.com/go-yaaf/yaaf-common/utils"
)

const (
	NOT_IMPLEMENTED  = "not implemented"
	NOT_SUPPORTED    = "not supported"
	TABLE_NOT_EXISTS = "DbTable does not exist"
)

func checkContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

// region Database store definitions -----------------------------------------------------------------------------------

// InMemoryDatabase represents an in-memory database implementation using maps.
// It implements the IDatabase interface and is primarily used for testing and development.
type InMemoryDatabase struct {
	mu sync.RWMutex
	Db map[string]ITable `json:"db"` // Db is a map of table names to ITable instances.
}

// resolveTableName determines the table name for a given entity.
// It handles shard keys and template replacements (e.g., {{year}}, {{month}}).
func (d *InMemoryDatabase) resolveTableName(ent entity.Entity, keys ...string) string {
	return tableName(ent.TABLE(), keys...)
}

func (d *InMemoryDatabase) getTable(name string) (ITable, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	tbl, ok := d.Db[name]
	return tbl, ok
}

func (d *InMemoryDatabase) getOrCreateTable(name string) ITable {
	d.mu.Lock()
	defer d.mu.Unlock()
	if tbl, ok := d.Db[name]; ok {
		return tbl
	}
	tbl := NewInMemTable()
	d.Db[name] = tbl
	return tbl
}

// tableName resolves the table name from entity class name and shard keys.
// It is a package-level helper used by other in-memory components.
func tableName(table string, keys ...string) (tblName string) {
	tblName = table

	if len(keys) == 0 {
		return tblName
	}

	// replace accountId placeholder with the first key
	tblName = strings.ReplaceAll(tblName, "{{accountId}}", "{{0}}")

	for idx, key := range keys {
		placeHolder := fmt.Sprintf("{{%d}}", idx)
		tblName = strings.ReplaceAll(tblName, placeHolder, key)
	}

	now := time.Now()
	// Replace templates: {{year}}
	tblName = strings.ReplaceAll(tblName, "{{year}}", now.Format("2006"))

	// Replace templates: {{month}}
	tblName = strings.ReplaceAll(tblName, "{{month}}", now.Format("01"))

	return tblName
}

// endregion

// region Factory and connectivity methods for Database ----------------------------------------------------------------

// NewInMemoryDatabase creates a new instance of InMemoryDatabase.
func NewInMemoryDatabase() (IDatabase, error) {
	return &InMemoryDatabase{
		Db: make(map[string]ITable),
	}, nil
}

// Ping tests the database connectivity (always returns nil for in-memory database unless ctx is cancelled).
func (d *InMemoryDatabase) Ping(ctx context.Context, retries uint, intervalInSeconds uint) error {
	return checkContext(ctx)
}

// Close closes the database connection (no-op for in-memory database).
func (d *InMemoryDatabase) Close() error {
	logger.Debug("In memory database closed")
	return nil
}

// CloneDatabase returns a shared reference to the current database instance.
func (d *InMemoryDatabase) CloneDatabase() (IDatabase, error) {
	return d, nil
}

// endregion

// region Database store Basic CRUD methods ----------------------------------------------------------------------------

// Get retrieves a single entity by its ID.
func (d *InMemoryDatabase) Get(ctx context.Context, factory entity.EntityFactory, entityID string, keys ...string) (result entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	ent := factory()
	name := d.resolveTableName(ent, keys...)
	if table, ok := d.getTable(name); ok {
		return table.Get(entityID)
	}
	return nil, fmt.Errorf("table not found: %s", name)
}

// List retrieves a list of entities by their IDs.
func (d *InMemoryDatabase) List(ctx context.Context, factory entity.EntityFactory, entityIDs []string, keys ...string) (list []entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	ent := factory()
	name := d.resolveTableName(ent, keys...)

	list = make([]entity.Entity, 0, len(entityIDs))

	if table, ok := d.getTable(name); ok {
		for _, id := range entityIDs {
			if item, err := table.Get(id); err == nil {
				list = append(list, item)
			}
		}
		return list, nil
	}
	return list, errors.New(TABLE_NOT_EXISTS)
}

// Exists checks if an entity exists by its ID.
func (d *InMemoryDatabase) Exists(ctx context.Context, factory entity.EntityFactory, entityID string, keys ...string) (result bool, err error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	ent := factory()
	name := d.resolveTableName(ent, keys...)
	if table, ok := d.getTable(name); ok {
		if _, err := table.Get(entityID); err == nil {
			return true, nil
		}
	}
	return false, nil
}

// Insert inserts a new entity into the database.
func (d *InMemoryDatabase) Insert(ctx context.Context, ent entity.Entity) (added entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	name := d.resolveTableName(ent, ent.KEY())
	return d.getOrCreateTable(name).Insert(ent)
}

// Update updates an existing entity in the database.
func (d *InMemoryDatabase) Update(ctx context.Context, ent entity.Entity) (updated entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	name := d.resolveTableName(ent, ent.KEY())
	if table, ok := d.getTable(name); ok {
		return table.Update(ent)
	}
	return nil, fmt.Errorf("table not found: %s", name)
}

// Upsert inserts or updates an entity in the database.
func (d *InMemoryDatabase) Upsert(ctx context.Context, ent entity.Entity) (updated entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	name := d.resolveTableName(ent, ent.KEY())
	tbl := d.getOrCreateTable(name)
	if _, err := tbl.Get(ent.ID()); err == nil {
		return tbl.Update(ent)
	}
	return tbl.Insert(ent)
}

// Delete deletes an entity from the database by its ID.
func (d *InMemoryDatabase) Delete(ctx context.Context, factory entity.EntityFactory, entityID string, keys ...string) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	ent := factory()
	name := d.resolveTableName(ent, keys...)
	if table, ok := d.getTable(name); ok {
		return table.Delete(entityID)
	}
	return fmt.Errorf("table not found: %s", name)
}

// BulkInsert inserts multiple entities into the database.
func (d *InMemoryDatabase) BulkInsert(ctx context.Context, entities []entity.Entity) (affected int64, err error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	if len(entities) == 0 {
		return 0, nil
	}
	for _, ent := range entities {
		if err := checkContext(ctx); err != nil {
			return affected, err
		}
		if _, err := d.Insert(ctx, ent); err == nil {
			affected++
		}
	}
	return affected, nil
}

// BulkUpdate updates multiple entities in the database.
func (d *InMemoryDatabase) BulkUpdate(ctx context.Context, entities []entity.Entity) (affected int64, err error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	if len(entities) == 0 {
		return 0, nil
	}
	for _, ent := range entities {
		if err := checkContext(ctx); err != nil {
			return affected, err
		}
		if _, err := d.Update(ctx, ent); err == nil {
			affected++
		}
	}
	return affected, nil
}

// BulkUpsert inserts or updates multiple entities in the database.
func (d *InMemoryDatabase) BulkUpsert(ctx context.Context, entities []entity.Entity) (affected int64, err error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	if len(entities) == 0 {
		return 0, nil
	}
	for _, ent := range entities {
		if err := checkContext(ctx); err != nil {
			return affected, err
		}
		if _, err := d.Upsert(ctx, ent); err == nil {
			affected++
		}
	}
	return affected, nil
}

// BulkDelete deletes multiple entities from the database by their IDs.
func (d *InMemoryDatabase) BulkDelete(ctx context.Context, factory entity.EntityFactory, entityIDs []string, keys ...string) (affected int64, err error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	if len(entityIDs) == 0 {
		return 0, nil
	}
	for _, entityID := range entityIDs {
		if err := checkContext(ctx); err != nil {
			return affected, err
		}
		if err := d.Delete(ctx, factory, entityID, keys...); err == nil {
			affected++
		}
	}
	return affected, nil
}

// SetField updates a single field of an entity.
func (d *InMemoryDatabase) SetField(ctx context.Context, factory entity.EntityFactory, entityID string, field string, value any, keys ...string) (err error) {
	fields := map[string]any{field: value}
	return d.SetFields(ctx, factory, entityID, fields, keys...)
}

// SetFields updates multiple fields of an entity.
func (d *InMemoryDatabase) SetFields(ctx context.Context, factory entity.EntityFactory, entityID string, fields map[string]any, keys ...string) (err error) {
	ent, fe := d.Get(ctx, factory, entityID, keys...)
	if fe != nil {
		return fe
	}

	// convert entity to Json
	js, fe := utils.JsonUtils().ToJson(ent)
	if fe != nil {
		return fe
	}

	// set fields
	for k, v := range fields {
		js[k] = v
	}

	toSet, fe := utils.JsonUtils().FromJson(factory, js)
	if fe != nil {
		return fe
	}

	_, fe = d.Update(ctx, toSet)
	return fe
}

// BulkSetFields updates a specific field of multiple entities in a single transaction.
func (d *InMemoryDatabase) BulkSetFields(ctx context.Context, factory entity.EntityFactory, field string, values map[string]any, keys ...string) (affected int64, error error) {
	list, _, fe := d.Query(factory).Find(ctx, keys...)
	if fe != nil {
		return 0, fe
	}

	// convert entity to Json
	count := 0
	for _, ent := range list {
		if err := checkContext(ctx); err != nil {
			return int64(count), err
		}
		val, ok := values[ent.ID()]
		if !ok {
			continue
		}
		js, err := utils.JsonUtils().ToJson(ent)
		if err != nil {
			return 0, err
		}

		js[field] = val
		if toSet, _ := utils.JsonUtils().FromJson(factory, js); toSet != nil {
			if _, er := d.Update(ctx, toSet); er == nil {
				count++
			}
		}
	}
	return int64(count), nil
}

// Query creates a new query builder for the specified entity factory.
func (d *InMemoryDatabase) Query(factory entity.EntityFactory) IQuery {
	return &inMemoryDatabaseQuery{
		db:         d,
		factory:    factory,
		allFilters: make([][]QueryFilter, 0),
		anyFilters: make([][]QueryFilter, 0),
		ascOrders:  make([]any, 0),
		descOrders: make([]any, 0),
		callbacks:  make([]func(in entity.Entity) entity.Entity, 0),
		limit:      100,
		page:       0,
	}
}

// AdvancedQuery creates a new advanced query builder (not implemented).
func (d *InMemoryDatabase) AdvancedQuery(factory entity.EntityFactory) IAdvancedQuery {
	panic("InMemoryDatabase: IAdvancedQuery is not implemented/supported")
}

// endregion

// region Database DDL and DML -----------------------------------------------------------------------------------------

// ExecuteDDL executes a Data Definition Language (DDL) query.
// The ddl parameter is a map of strings (table names) to array of strings (list of fields to index).
func (d *InMemoryDatabase) ExecuteDDL(ctx context.Context, ddl map[string][]string) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for table, fields := range ddl {
		logger.Debug("Creating DbTable: %s with fields indexes: %s", table, strings.Join(fields, ","))

		if _, ok := d.Db[table]; !ok {
			d.Db[table] = &InMemoryTable{DbTable: make(map[string]entity.Entity)}
		}
	}
	return nil
}

// ExecuteSQL executes a raw SQL query (not supported).
func (d *InMemoryDatabase) ExecuteSQL(ctx context.Context, sql string, args ...any) (affected int64, err error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	return 0, errors.New(NOT_SUPPORTED)
}

// ExecuteQuery executes a native SQL query (not supported).
func (d *InMemoryDatabase) ExecuteQuery(ctx context.Context, source, sql string, args ...any) ([]entity.Json, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	return nil, errors.New(NOT_SUPPORTED)
}

// DropTable drops a table and its related indexes.
func (d *InMemoryDatabase) DropTable(ctx context.Context, table string) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.Db, table)
	return nil
}

// PurgeTable removes all data from a table (truncate).
func (d *InMemoryDatabase) PurgeTable(ctx context.Context, table string) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.Db, table)
	return nil
}

// endregion

// region Backup and Restore Database ----------------------------------------------------------------

// TODO: Restore is not working properly since table holds Entity interface pointers

// Backup creates a backup of the database to a file.
func (d *InMemoryDatabase) Backup(path string) error {
	if strings.HasSuffix(path, ".json") {
		return d.backupJson(path)
	}
	return d.backupBinary(path)
}

// Restore restores the database from a backup file.
func (d *InMemoryDatabase) Restore(path string) error {
	if strings.HasSuffix(path, ".json") {
		return d.restoreJson(path)
	}
	return d.restoreBinary(path)
}

// backupJson backs up the database to a file in JSON format.
func (d *InMemoryDatabase) backupJson(path string) (retErr error) {
	// Ensure path
	folders := filepath.Dir(path)
	if err := os.MkdirAll(folders, 0755); err != nil {
		return err
	}

	// create file
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := file.Close(); cerr != nil && retErr == nil {
			retErr = cerr
		}
	}()

	d.mu.RLock()
	defer d.mu.RUnlock()

	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	return enc.Encode(d.Db)
}

// backupBinary backs up the database to a file in binary format.
func (d *InMemoryDatabase) backupBinary(path string) (retErr error) {
	// Ensure path
	folders := filepath.Dir(path)
	if err := os.MkdirAll(folders, 0755); err != nil {
		return err
	}

	// create file
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := file.Close(); cerr != nil && retErr == nil {
			retErr = cerr
		}
	}()

	d.mu.RLock()
	defer d.mu.RUnlock()

	enc := gob.NewEncoder(file)
	return enc.Encode(d.Db)
}

// restoreJson restores the database from a JSON file.
func (d *InMemoryDatabase) restoreJson(path string) error {
	// open file
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	dec := json.NewDecoder(file)
	dst := make(map[string]*InMemoryTable)
	return dec.Decode(&dst)
}

// restoreBinary restores the database from a binary file.
func (d *InMemoryDatabase) restoreBinary(path string) error {
	// open file
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	d.mu.Lock()
	defer d.mu.Unlock()

	dec := gob.NewDecoder(file)
	return dec.Decode(&d.Db)
}

// endregion
