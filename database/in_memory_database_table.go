package database

import (
	"fmt"
	"sync"

	"github.com/go-yaaf/yaaf-common/entity"
)

// ITable defines the interface for a database table.
// It provides methods for basic CRUD operations on entities within the table.
type ITable interface {

	// Get retrieves a single entity by its ID.
	Get(entityID string) (ent entity.Entity, err error)

	// Exists checks if an entity exists by its ID.
	Exists(entityID string) (result bool, err error)

	// Insert inserts a new entity into the table.
	Insert(ent entity.Entity) (added entity.Entity, err error)

	// Update updates an existing entity in the table.
	Update(ent entity.Entity) (added entity.Entity, err error)

	// Upsert inserts or updates an entity in the table.
	Upsert(ent entity.Entity) (added entity.Entity, err error)

	// Delete deletes an entity from the table by its ID.
	Delete(entityID string) (err error)

	// Table returns the underlying map storage of the table.
	Table() (result map[string]entity.Entity)
}

// In memory DbTable implementation --------------------------------------------------------------------------------------

// InMemoryTable represents an in-memory implementation of the ITable interface.
// It uses a map to store entities.
type InMemoryTable struct {
	mu      sync.RWMutex
	DbTable map[string]entity.Entity `json:"dbTable"` // DbTable is the underlying map storage.
}

// NewInMemTable creates a new instance of InMemoryTable.
func NewInMemTable() ITable {
	return &InMemoryTable{DbTable: make(map[string]entity.Entity)}
}

// Get retrieves a single entity by its ID.
func (tbl *InMemoryTable) Get(entityID string) (ent entity.Entity, err error) {
	tbl.mu.RLock()
	defer tbl.mu.RUnlock()
	if ent, ok := tbl.DbTable[entityID]; ok {
		return ent, nil
	}
	return nil, fmt.Errorf("item not found")
}

// Exists checks if an entity exists by its ID.
func (tbl *InMemoryTable) Exists(entityID string) (result bool, err error) {
	tbl.mu.RLock()
	defer tbl.mu.RUnlock()
	_, ok := tbl.DbTable[entityID]
	return ok, nil
}

// Insert inserts a new entity into the table.
func (tbl *InMemoryTable) Insert(ent entity.Entity) (added entity.Entity, err error) {
	tbl.mu.Lock()
	defer tbl.mu.Unlock()
	if tbl.DbTable == nil {
		tbl.DbTable = make(map[string]entity.Entity)
	}
	entityID := ent.ID()
	if _, ok := tbl.DbTable[entityID]; ok {
		return nil, fmt.Errorf("item exists")
	}
	tbl.DbTable[entityID] = ent
	return ent, nil
}

// Update updates an existing entity in the table.
func (tbl *InMemoryTable) Update(ent entity.Entity) (added entity.Entity, err error) {
	tbl.mu.Lock()
	defer tbl.mu.Unlock()
	entityID := ent.ID()
	if _, ok := tbl.DbTable[entityID]; ok {
		tbl.DbTable[entityID] = ent
		return ent, nil
	}
	return nil, fmt.Errorf("item not exists")
}

// Upsert inserts or updates an entity in the table.
func (tbl *InMemoryTable) Upsert(ent entity.Entity) (added entity.Entity, err error) {
	tbl.mu.Lock()
	defer tbl.mu.Unlock()
	if tbl.DbTable == nil {
		tbl.DbTable = make(map[string]entity.Entity)
	}
	tbl.DbTable[ent.ID()] = ent
	return ent, nil
}

// Delete deletes an entity from the table by its ID.
func (tbl *InMemoryTable) Delete(entityID string) (err error) {
	tbl.mu.Lock()
	defer tbl.mu.Unlock()
	if _, ok := tbl.DbTable[entityID]; ok {
		delete(tbl.DbTable, entityID)
		return nil
	}
	return fmt.Errorf("item not found")
}

// Table returns a shallow copy of the underlying map storage of the table.
func (tbl *InMemoryTable) Table() (result map[string]entity.Entity) {
	tbl.mu.RLock()
	defer tbl.mu.RUnlock()
	cp := make(map[string]entity.Entity, len(tbl.DbTable))
	for k, v := range tbl.DbTable {
		cp[k] = v
	}
	return cp
}
