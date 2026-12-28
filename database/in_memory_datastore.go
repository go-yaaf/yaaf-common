package database

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/go-yaaf/yaaf-common/entity"
	"github.com/go-yaaf/yaaf-common/logger"
	"github.com/go-yaaf/yaaf-common/utils"
)

const (
	INDEX_NOT_EXISTS = "index does not exist"
)

// region Datastore definitions ----------------------------------------------------------------------------------------

// InMemoryDatastore represents an in-memory implementation of the IDatastore interface.
// It uses a map to store data (simulating tables/collections) and is primarily used for testing and development.
type InMemoryDatastore struct {
	mu sync.RWMutex
	Db map[string]ITable `json:"db"` // Db is a map of collection names to ITable instances.
}

// resolveTableName determines the table name for a given entity.
func (d *InMemoryDatastore) resolveTableName(ent entity.Entity, keys ...string) string {
	return tableName(ent.TABLE(), keys...)
}

func (d *InMemoryDatastore) getTable(name string) (ITable, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	tbl, ok := d.Db[name]
	return tbl, ok
}

func (d *InMemoryDatastore) getOrCreateTable(name string) ITable {
	d.mu.Lock()
	defer d.mu.Unlock()
	if tbl, ok := d.Db[name]; ok {
		return tbl
	}
	tbl := NewInMemTable()
	d.Db[name] = tbl
	return tbl
}

// indexName resolves index name from entity name (alias for tableName for backward compatibility).
func indexName(table string, keys ...string) (name string) {
	return tableName(table, keys...)
}

// endregion

// region Factory and connectivity methods for Datastore ---------------------------------------------------------------

// NewInMemoryDatastore creates a new instance of InMemoryDatastore.
func NewInMemoryDatastore() (IDatastore, error) {
	return &InMemoryDatastore{
		Db: make(map[string]ITable),
	}, nil
}

// Ping tests the datastore connectivity (always returns nil for in-memory datastore unless ctx is cancelled).
func (d *InMemoryDatastore) Ping(ctx context.Context, retries uint, intervalInSeconds uint) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	logger.Debug("Pinging %d times with %d interval", retries, intervalInSeconds)
	return nil
}

// Close closes the datastore connection (no-op for in-memory datastore).
func (d *InMemoryDatastore) Close() error {
	logger.Debug("In memory datastore closed")
	return nil
}

// CloneDatastore returns a shared reference to the current datastore instance.
func (d *InMemoryDatastore) CloneDatastore() (IDatastore, error) {
	return d, nil
}

// endregion

// region Datastore Basic CRUD methods ---------------------------------------------------------------------------------

// Get retrieves a single entity by its ID.
func (d *InMemoryDatastore) Get(ctx context.Context, factory entity.EntityFactory, entityID string, keys ...string) (result entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	ent := factory()
	name := d.resolveTableName(ent, keys...)
	if table, ok := d.getTable(name); ok {
		return table.Get(entityID)
	}
	return nil, fmt.Errorf("collection not found: %s", name)
}

// List retrieves a list of entities by their IDs.
func (d *InMemoryDatastore) List(ctx context.Context, factory entity.EntityFactory, entityIDs []string, keys ...string) (list []entity.Entity, err error) {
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
	return list, fmt.Errorf("collection not found: %s", name)
}

// Exists checks if an entity exists by its ID.
func (d *InMemoryDatastore) Exists(ctx context.Context, factory entity.EntityFactory, entityID string, keys ...string) (result bool, err error) {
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

// Insert inserts a new entity into the datastore.
func (d *InMemoryDatastore) Insert(ctx context.Context, ent entity.Entity) (added entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	name := d.resolveTableName(ent, ent.KEY())
	return d.getOrCreateTable(name).Insert(ent)
}

// Update updates an existing entity in the datastore.
func (d *InMemoryDatastore) Update(ctx context.Context, ent entity.Entity) (updated entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	name := d.resolveTableName(ent, ent.KEY())
	if table, ok := d.getTable(name); ok {
		return table.Update(ent)
	}
	return nil, fmt.Errorf("collection not found: %s", name)
}

// Upsert inserts or updates an entity in the datastore.
func (d *InMemoryDatastore) Upsert(ctx context.Context, ent entity.Entity) (updated entity.Entity, err error) {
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

// Delete deletes an entity from the datastore by its ID.
func (d *InMemoryDatastore) Delete(ctx context.Context, factory entity.EntityFactory, entityID string, keys ...string) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	ent := factory()
	name := d.resolveTableName(ent, keys...)
	if table, ok := d.getTable(name); ok {
		return table.Delete(entityID)
	}
	return fmt.Errorf("collection not found: %s", name)
}

// BulkInsert inserts multiple entities into the datastore.
func (d *InMemoryDatastore) BulkInsert(ctx context.Context, entities []entity.Entity) (affected int64, err error) {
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

// BulkUpdate updates multiple entities in the datastore.
func (d *InMemoryDatastore) BulkUpdate(ctx context.Context, entities []entity.Entity) (affected int64, err error) {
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

// BulkUpsert inserts or updates multiple entities in the datastore.
func (d *InMemoryDatastore) BulkUpsert(ctx context.Context, entities []entity.Entity) (affected int64, err error) {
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

// BulkDelete deletes multiple entities from the datastore by their IDs.
func (d *InMemoryDatastore) BulkDelete(ctx context.Context, factory entity.EntityFactory, entityIDs []string, keys ...string) (affected int64, err error) {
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
func (d *InMemoryDatastore) SetField(ctx context.Context, factory entity.EntityFactory, entityID string, field string, value any, keys ...string) (err error) {
	fields := map[string]any{field: value}
	return d.SetFields(ctx, factory, entityID, fields, keys...)
}

// SetFields updates multiple fields of an entity.
func (d *InMemoryDatastore) SetFields(ctx context.Context, factory entity.EntityFactory, entityID string, fields map[string]any, keys ...string) (err error) {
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
func (d *InMemoryDatastore) BulkSetFields(ctx context.Context, factory entity.EntityFactory, field string, values map[string]any, keys ...string) (affected int64, error error) {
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
func (d *InMemoryDatastore) Query(factory entity.EntityFactory) IQuery {
	return &inMemoryDatastoreQuery{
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

// endregion

// region Datastore Index methods --------------------------------------------------------------------------------------

// IndexExists tests if index exists
func (d *InMemoryDatastore) IndexExists(ctx context.Context, indexName string) (exists bool) {
	if err := checkContext(ctx); err != nil {
		return false
	}
	_, ok := d.getTable(indexName)
	return ok
}

// CreateIndex creates an index on the specified fields (no-op for in-memory datastore).
func (d *InMemoryDatastore) CreateIndex(ctx context.Context, indexName string) (name string, err error) {
	if err := checkContext(ctx); err != nil {
		return "", err
	}
	d.getOrCreateTable(indexName)
	return indexName, nil
}

// CreateEntityIndex creates an index for the entity (no-op for in-memory datastore).
func (d *InMemoryDatastore) CreateEntityIndex(ctx context.Context, factory entity.EntityFactory, key string) (name string, err error) {
	if err := checkContext(ctx); err != nil {
		return "", err
	}
	idxName := d.resolveTableName(factory(), key)
	d.getOrCreateTable(idxName)
	return idxName, nil
}

// ListIndices retrieves a list of existing indices.
func (d *InMemoryDatastore) ListIndices(ctx context.Context, pattern string) (map[string]int, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	result := make(map[string]int)
	for name, table := range d.Db {
		if strings.Contains(name, pattern) {
			result[name] = len(table.Table())
		}
	}
	return result, nil
}

// DropIndex drops an index (no-op for in-memory datastore).
func (d *InMemoryDatastore) DropIndex(ctx context.Context, indexName string) (ack bool, err error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.Db[indexName]; !ok {
		return false, nil
	}
	delete(d.Db, indexName)
	return true, nil
}

// PurgeIndex removes all data from an index (truncate).
func (d *InMemoryDatastore) PurgeIndex(ctx context.Context, indexName string) (ack bool, err error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.Db[indexName]; !ok {
		return false, nil
	}
	delete(d.Db, indexName)
	return true, nil
}

// ExecuteQuery executes a native query (not implemented).
func (d *InMemoryDatastore) ExecuteQuery(ctx context.Context, source string, query string, args ...any) ([]entity.Json, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("not yet implemented")
}

// endregion
