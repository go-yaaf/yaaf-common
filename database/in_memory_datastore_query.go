package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-yaaf/yaaf-common/entity"
	"github.com/go-yaaf/yaaf-common/utils"
)

// region queryBuilder internal structure ------------------------------------------------------------------------------

type inMemoryDatastoreQuery struct {
	db         *InMemoryDatastore                     // A reference to the underlying IDatastore
	factory    entity.EntityFactory                   // The entity factory method
	allFilters [][]QueryFilter                        // List of lists of AND filters
	anyFilters [][]QueryFilter                        // List of lists of OR filters
	ascOrders  []any                                  // List of fields for ASC order
	descOrders []any                                  // List of fields for DESC order
	callbacks  []func(in entity.Entity) entity.Entity // List of entity transformation callback functions
	page       int                                    // Page number (for pagination)
	limit      int                                    // Page size: how many results in a page (for pagination)
	rangeField string                                 // Field name for range filter (must be timestamp field)
	rangeFrom  entity.Timestamp                       // Start timestamp for range filter
	rangeTo    entity.Timestamp                       // End timestamp for range filter
}

// endregion

// region QueryBuilder Construction Methods ----------------------------------------------------------------------------

// Apply adds a callback to apply on each result entity in the query
func (s *inMemoryDatastoreQuery) Apply(cb func(in entity.Entity) entity.Entity) IQuery {
	if cb != nil {
		s.callbacks = append(s.callbacks, cb)
	}
	return s
}

// Filter Add single field filter
func (s *inMemoryDatastoreQuery) Filter(filter QueryFilter) IQuery {
	if filter.IsActive() {
		s.allFilters = append(s.allFilters, []QueryFilter{filter})
	}
	return s
}

// Range add time frame filter on specific time field
func (s *inMemoryDatastoreQuery) Range(field string, from entity.Timestamp, to entity.Timestamp) IQuery {
	s.rangeField = field
	s.rangeFrom = from
	s.rangeTo = to
	return s
}

// MatchAll Add list of filters, all of them should be satisfied (AND)
func (s *inMemoryDatastoreQuery) MatchAll(filters ...QueryFilter) IQuery {
	list := make([]QueryFilter, 0, len(filters))
	for _, filter := range filters {
		if filter.IsActive() {
			list = append(list, filter)
		}
	}
	s.allFilters = append(s.allFilters, list)
	return s
}

// MatchAny Add list of filters, any of them should be satisfied (OR)
func (s *inMemoryDatastoreQuery) MatchAny(filters ...QueryFilter) IQuery {
	list := make([]QueryFilter, 0, len(filters))
	for _, filter := range filters {
		if filter.IsActive() {
			list = append(list, filter)
		}
	}
	s.anyFilters = append(s.anyFilters, list)
	return s
}

// Sort Add sort order by field, expects sort parameter in the following form: field_name (Ascending) or field_name- (Descending)
func (s *inMemoryDatastoreQuery) Sort(sort string) IQuery {
	if sort == "" {
		return s
	}

	// as a default, order will be ASC
	if strings.HasSuffix(sort, "-") {
		s.descOrders = append(s.descOrders, sort[:len(sort)-1])
	} else if strings.HasSuffix(sort, "+") {
		s.ascOrders = append(s.ascOrders, sort[:len(sort)-1])
	} else {
		s.ascOrders = append(s.ascOrders, sort)
	}
	return s
}

// Limit Set page size limit (for pagination)
func (s *inMemoryDatastoreQuery) Limit(limit int) IQuery {
	s.limit = limit
	return s
}

// Page Set requested page number (used for pagination)
func (s *inMemoryDatastoreQuery) Page(page int) IQuery {
	s.page = page
	return s
}

// endregion

// region QueryBuilder Execution Methods -------------------------------------------------------------------------------

// List Execute a query to get list of entities by IDs (the criteria is ignored)
func (s *inMemoryDatastoreQuery) List(ctx context.Context, entityIDs []string, keys ...string) (out []entity.Entity, err error) {
	result, err := s.db.List(ctx, s.factory, entityIDs, keys...)
	if err != nil {
		return nil, err
	}

	out = make([]entity.Entity, 0, len(result))
	for _, ent := range result {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		if transformed := s.processCallbacks(ent); transformed != nil {
			out = append(out, transformed)
		}
	}
	return out, nil
}

// Find Execute query based on the criteria, order and pagination
// On each record, after the marshaling the result shall be transformed via the query callback chain
func (s *inMemoryDatastoreQuery) Find(ctx context.Context, keys ...string) (out []entity.Entity, total int64, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, 0, err
	}
	ent := s.factory()
	index := indexName(ent.TABLE(), keys...)

	tbl, ok := s.db.getTable(index)
	if !ok {
		return nil, 0, errors.New(INDEX_NOT_EXISTS)
	}

	// Apply filters
	for _, item := range tbl.Table() {
		if err := checkContext(ctx); err != nil {
			return nil, 0, err
		}
		if s.filter(item) == nil {
			continue
		}

		if transformed := s.processCallbacks(item); transformed != nil {
			out = append(out, transformed)
		}
	}

	return out, int64(len(out)), nil
}

// Select is similar to find but with ability to retrieve specific fields
func (s *inMemoryDatastoreQuery) Select(ctx context.Context, fields ...string) ([]entity.Json, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	return nil, errors.New(NOT_IMPLEMENTED)
}

// Count executes a query based on the criteria, order and pagination
// Returns only the count of matching rows
func (s *inMemoryDatastoreQuery) Count(ctx context.Context, keys ...string) (total int64, err error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	ent := s.factory()
	table := tableName(ent.TABLE(), keys...)

	tbl, ok := s.db.getTable(table)
	if !ok {
		return 0, errors.New(TABLE_NOT_EXISTS)
	}

	// Apply filters
	for _, item := range tbl.Table() {
		if err := checkContext(ctx); err != nil {
			return 0, err
		}
		if s.filter(item) == nil {
			continue
		}

		if transformed := s.processCallbacks(item); transformed != nil {
			total++
		}
	}

	return total, nil
}

// Aggregation Execute the query based on the criteria, order and pagination and return the provided aggregation function on the field
func (s *inMemoryDatastoreQuery) Aggregation(ctx context.Context, field string, function AggFunc, keys ...string) (value float64, err error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("not yet implemented")
}

// GroupCount Execute the query based on the criteria, grouped by field and return count per group
func (s *inMemoryDatastoreQuery) GroupCount(ctx context.Context, field string, keys ...string) (out map[any]int64, total int64, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, 0, err
	}
	return nil, 0, fmt.Errorf("not yet implemented")
}

// GroupAggregation Execute the query based on the criteria, order and pagination and return the aggregated value per group
func (s *inMemoryDatastoreQuery) GroupAggregation(ctx context.Context, field string, function AggFunc, keys ...string) (out map[any]entity.Tuple[int64, float64], total float64, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, 0, err
	}
	return nil, 0, fmt.Errorf("not yet implemented")
}

// Histogram returns a time series data points based on the time field, supported intervals: Minute, Hour, Day, week, month
func (s *inMemoryDatastoreQuery) Histogram(ctx context.Context, field string, function AggFunc, timeField string, interval time.Duration, keys ...string) (out map[entity.Timestamp]entity.Tuple[int64, float64], total float64, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, 0, err
	}
	return nil, 0, fmt.Errorf("not yet implemented")
}

// Histogram2D returns a two-dimensional time series data points based on the time field, supported intervals: Minute, Hour, Day, week, month
func (s *inMemoryDatastoreQuery) Histogram2D(ctx context.Context, field string, function AggFunc, dim, timeField string, interval time.Duration, keys ...string) (out map[entity.Timestamp]map[any]entity.Tuple[int64, float64], total float64, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, 0, err
	}
	return nil, 0, fmt.Errorf("not yet implemented")
}

// FindSingle Execute query based on the where criteria to get a single (the first) result
func (s *inMemoryDatastoreQuery) FindSingle(ctx context.Context, keys ...string) (ent entity.Entity, err error) {
	list, _, fe := s.Find(ctx, keys...)
	if fe != nil {
		return nil, fe
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("not found")
	}
	return list[0], nil
}

// GetMap Execute query based on the criteria, order and pagination and return the results as a map of id->Entity
func (s *inMemoryDatastoreQuery) GetMap(ctx context.Context, keys ...string) (out map[string]entity.Entity, err error) {
	list, _, fe := s.Find(ctx, keys...)
	if fe != nil {
		return nil, fe
	}
	out = make(map[string]entity.Entity, len(list))
	for _, ent := range list {
		out[ent.ID()] = ent
	}
	return out, nil
}

// GetIDs Execute query based on the where criteria, order and pagination and return the results as a list of Ids
func (s *inMemoryDatastoreQuery) GetIDs(ctx context.Context, keys ...string) (out []string, err error) {
	list, _, fe := s.Find(ctx, keys...)
	if fe != nil {
		return nil, fe
	}
	out = make([]string, 0, len(list))
	for _, ent := range list {
		out = append(out, ent.ID())
	}
	return out, nil
}

// Delete Execute delete command based on the where criteria
func (s *inMemoryDatastoreQuery) Delete(ctx context.Context, keys ...string) (total int64, err error) {
	list, _, fe := s.Find(ctx, keys...)
	if fe != nil {
		return 0, fe
	}
	deleteIds := make([]string, 0, len(list))
	for _, ent := range list {
		deleteIds = append(deleteIds, ent.ID())
	}
	return s.db.BulkDelete(ctx, s.factory, deleteIds, keys...)
}

// SetField Update single field of all the documents meeting the criteria in a single transaction
func (s *inMemoryDatastoreQuery) SetField(ctx context.Context, field string, value any, keys ...string) (total int64, err error) {
	fields := map[string]any{field: value}
	return s.SetFields(ctx, fields, keys...)
}

// SetFields Update multiple fields of all the documents meeting the criteria in a single transaction
func (s *inMemoryDatastoreQuery) SetFields(ctx context.Context, fields map[string]any, keys ...string) (total int64, err error) {
	list, _, fe := s.Find(ctx, keys...)
	if fe != nil {
		return 0, fe
	}

	changeList := make([]entity.Entity, 0, len(list))
	for _, ent := range list {
		if err := checkContext(ctx); err != nil {
			return 0, err
		}
		raw, er := utils.JsonUtils().ToJson(ent)
		if er != nil {
			continue
		}

		for f, v := range fields {
			raw[f] = v
		}

		if changed, _ := utils.JsonUtils().FromJson(s.factory, raw); changed != nil {
			changeList = append(changeList, changed)
		}
	}

	return s.db.BulkUpdate(ctx, changeList)
}

// endregion

// region QueryBuilder Internal Methods --------------------------------------------------------------------------------
// Filter entity based on conditions
func (s *inMemoryDatastoreQuery) filter(in entity.Entity) (out entity.Entity) {
	// convert entity to Json
	raw, fe := utils.JsonUtils().ToJson(in)
	if fe != nil {
		return in
	}

	// Evaluate range filter locally without mutating s.allFilters
	if len(s.rangeField) > 0 {
		if !testField(raw, F(s.rangeField).Between(s.rangeFrom, s.rangeTo)) {
			return nil
		}
	}

	// Apply All (AND) filters
	for _, andList := range s.allFilters {
		for _, fq := range andList {
			if !testField(raw, fq) {
				return nil
			}
		}
	}

	// Apply Any (OR) filters
	for _, orList := range s.anyFilters {
		if len(orList) == 0 {
			continue
		}
		matched := false
		for _, fq := range orList {
			if testField(raw, fq) {
				matched = true
				break
			}
		}
		if !matched {
			return nil
		}
	}
	return in
}

// Transform the entity through the chain of callbacks
func (s *inMemoryDatastoreQuery) processCallbacks(in entity.Entity) (out entity.Entity) {
	if len(s.callbacks) == 0 {
		return in
	}

	tmp := in
	for _, cb := range s.callbacks {
		out = cb(tmp)
		if out == nil {
			return nil
		}
		tmp = out
	}
	return out
}

// endregion

// region QueryBuilder ToString Methods --------------------------------------------------------------------------------

// ToString Get the string representation of the query
func (s *inMemoryDatastoreQuery) ToString() string {
	// Create Json representing the internal builder
	if bytes, err := entity.Marshal(s); err != nil {
		return err.Error()
	} else {
		return string(bytes)
	}
}

// endregion
