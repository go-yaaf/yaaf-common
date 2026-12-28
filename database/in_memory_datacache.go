package database

import (
	"container/list"
	"context"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/go-yaaf/yaaf-common/entity"
	"github.com/go-yaaf/yaaf-common/logger"
	"github.com/go-yaaf/yaaf-common/utils/cache"
)

// region Database store definitions -----------------------------------------------------------------------------------

// InMemoryDataCache represents an in-memory implementation of the IDataCache interface.
// It uses a TTL cache for keys and maps for lists.
// It is primarily used for testing and development.
type InMemoryDataCache struct {
	keys  *cache.Cache[string, any]
	lists map[string]*list.List

	mu sync.RWMutex
}

// endregion

// region Factory and connectivity methods for Database ----------------------------------------------------------------

// NewInMemoryDataCache creates a new instance of InMemoryDataCache.
func NewInMemoryDataCache() (IDataCache, error) {
	return &InMemoryDataCache{
		keys:  cache.NewTtlCache[string, any](),
		lists: make(map[string]*list.List),
	}, nil
}

// Ping tests the cache connectivity (always returns nil for in-memory cache unless ctx is cancelled).
func (dc *InMemoryDataCache) Ping(ctx context.Context, retries uint, interval uint) error {
	return checkContext(ctx)
}

// Close closes the cache and frees resources.
func (dc *InMemoryDataCache) Close() error {
	if dc.keys != nil {
		dc.keys.Close()
	}
	logger.Debug("In memory data-cache closed")
	return nil
}

// CloneDataCache creates a copy of the current cache instance.
func (dc *InMemoryDataCache) CloneDataCache() (IDataCache, error) {
	return dc, nil
}

// endregion

// region Key actions ----------------------------------------------------------------------------------------------

// Get retrieves the value of a key.
func (dc *InMemoryDataCache) Get(ctx context.Context, factory entity.EntityFactory, key string) (result entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	value, ok := dc.keys.Get(key)
	if !ok {
		return nil, fmt.Errorf("key %s not found", key)
	}
	ent, ok := value.(entity.Entity)
	if !ok {
		return nil, fmt.Errorf("value for key %s is not an entity", key)
	}
	return ent, nil
}

// GetRaw retrieves the raw value of a key.
func (dc *InMemoryDataCache) GetRaw(ctx context.Context, key string) (res []byte, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	value, ok := dc.keys.Get(key)
	if !ok {
		return nil, fmt.Errorf("key %s not found", key)
	}
	b, ok := value.([]byte)
	if !ok {
		return nil, fmt.Errorf("value for key %s is not a byte slice", key)
	}
	return b, nil
}

// GetKeys retrieves the values of all the given keys.
func (dc *InMemoryDataCache) GetKeys(ctx context.Context, factory entity.EntityFactory, keys ...string) (results []entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	results = make([]entity.Entity, 0, len(keys))
	for _, key := range keys {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		if ent, fe := dc.Get(ctx, factory, key); fe == nil {
			results = append(results, ent)
		}
	}
	return results, nil
}

// GetRawKeys retrieves the raw values of all the given keys.
func (dc *InMemoryDataCache) GetRawKeys(ctx context.Context, keys ...string) ([]entity.Tuple[string, []byte], error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	results := make([]entity.Tuple[string, []byte], 0, len(keys))
	for _, key := range keys {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		if b, fe := dc.GetRaw(ctx, key); fe == nil {
			results = append(results, entity.Tuple[string, []byte]{Key: key, Value: b})
		}
	}
	return results, nil
}

// Set stores a value for a key with an optional expiration time.
func (dc *InMemoryDataCache) Set(ctx context.Context, key string, ent entity.Entity, expiration ...time.Duration) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if len(expiration) == 0 {
		dc.keys.Set(key, ent)
	} else {
		dc.keys.SetWithTTL(key, ent, expiration[0])
	}
	return nil
}

// SetRaw stores a raw value for a key with an optional expiration time.
func (dc *InMemoryDataCache) SetRaw(ctx context.Context, key string, bytes []byte, expiration ...time.Duration) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if len(expiration) == 0 {
		dc.keys.Set(key, bytes)
	} else {
		dc.keys.SetWithTTL(key, bytes, expiration[0])
	}
	return nil
}

// SetNX stores a value for a key only if it does not exist, with an optional expiration time.
// Returns true if the key was set, false otherwise.
func (dc *InMemoryDataCache) SetNX(ctx context.Context, key string, ent entity.Entity, expiration ...time.Duration) (bool, error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	if _, exists := dc.keys.Get(key); exists {
		return false, nil
	}
	if len(expiration) == 0 {
		dc.keys.Set(key, ent)
	} else {
		dc.keys.SetWithTTL(key, ent, expiration[0])
	}
	return true, nil
}

// SetRawNX stores a raw value for a key only if it does not exist, with an optional expiration time.
// Returns true if the key was set, false otherwise.
func (dc *InMemoryDataCache) SetRawNX(ctx context.Context, key string, bytes []byte, expiration ...time.Duration) (bool, error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	if _, exists := dc.keys.Get(key); exists {
		return false, nil
	}
	if len(expiration) == 0 {
		dc.keys.Set(key, bytes)
	} else {
		dc.keys.SetWithTTL(key, bytes, expiration[0])
	}
	return true, nil
}

// Add stores a value for a key only if it does not exist.
func (dc *InMemoryDataCache) Add(ctx context.Context, key string, ent entity.Entity, expiration time.Duration) (result bool, err error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	if _, exists := dc.keys.Get(key); exists {
		return false, nil
	}
	dc.keys.SetWithTTL(key, ent, expiration)
	return true, nil
}

// AddRaw stores a raw value for a key only if it does not exist.
func (dc *InMemoryDataCache) AddRaw(ctx context.Context, key string, bytes []byte, expiration time.Duration) (result bool, err error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	if _, exists := dc.keys.Get(key); exists {
		return false, nil
	}
	dc.keys.SetWithTTL(key, bytes, expiration)
	return true, nil
}

// Del removes one or more keys from the cache.
func (dc *InMemoryDataCache) Del(ctx context.Context, keys ...string) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	for _, key := range keys {
		dc.keys.Delete(key)
	}
	return nil
}

// Rename renames a key.
func (dc *InMemoryDataCache) Rename(ctx context.Context, key string, newKey string) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	if _, exists := dc.keys.Get(newKey); exists {
		return fmt.Errorf("key %s already exists", newKey)
	}
	val, exists := dc.keys.Get(key)
	if !exists {
		return fmt.Errorf("key %s not found", key)
	}
	dc.keys.Set(newKey, val)
	dc.keys.Delete(key)
	return nil
}

// Exists checks if a key exists in the cache.
func (dc *InMemoryDataCache) Exists(ctx context.Context, key string) (result bool, err error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	_, exists := dc.keys.Get(key)
	return exists, nil
}

// Scan iterates over keys matching the pattern (regex) starting from the cursor.
func (dc *InMemoryDataCache) Scan(ctx context.Context, from uint64, match string, count int64) (keys []string, cursor uint64, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, 0, err
	}
	var rex *regexp.Regexp
	if match != "" {
		rex, err = regexp.Compile(match)
		if err != nil {
			return nil, 0, fmt.Errorf("invalid scan pattern: %w", err)
		}
	}

	keys = make([]string, 0)
	cb := func(k string, v any) bool {
		if rex == nil || rex.MatchString(k) {
			keys = append(keys, k)
		}
		return true
	}
	dc.keys.Range(cb)
	return keys, 0, nil
}

// endregion

// region Hash actions ---------------------------------------------------------------------------------------------

// HGet retrieves the value of a hash field.
func (dc *InMemoryDataCache) HGet(ctx context.Context, factory entity.EntityFactory, key, field string) (result entity.Entity, err error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.Get(ctx, factory, hKey)
}

// HGetRaw retrieves the raw value of a hash field.
func (dc *InMemoryDataCache) HGetRaw(ctx context.Context, key, field string) ([]byte, error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.GetRaw(ctx, hKey)
}

// HKeys retrieves all the fields in a hash.
func (dc *InMemoryDataCache) HKeys(ctx context.Context, key string) (fields []string, err error) {
	pattern := "^" + regexp.QuoteMeta(key) + "@"
	keys, _, fe := dc.Scan(ctx, 0, pattern, 0)
	return keys, fe
}

// HGetAll retrieves all the fields and values in a hash.
func (dc *InMemoryDataCache) HGetAll(ctx context.Context, factory entity.EntityFactory, key string) (result map[string]entity.Entity, err error) {
	pattern := "^" + regexp.QuoteMeta(key) + "@"
	keys, _, err := dc.Scan(ctx, 0, pattern, 0)
	if err != nil {
		return nil, err
	}
	result = make(map[string]entity.Entity, len(keys))
	for _, k := range keys {
		if ent, fe := dc.Get(ctx, factory, k); fe == nil {
			result[k] = ent
		}
	}
	return result, nil
}

// HGetRawAll retrieves all the fields and raw values in a hash.
func (dc *InMemoryDataCache) HGetRawAll(ctx context.Context, key string) (result map[string][]byte, err error) {
	pattern := "^" + regexp.QuoteMeta(key) + "@"
	keys, _, err := dc.Scan(ctx, 0, pattern, 0)
	if err != nil {
		return nil, err
	}
	result = make(map[string][]byte, len(keys))
	for _, k := range keys {
		if b, fe := dc.GetRaw(ctx, k); fe == nil {
			result[k] = b
		}
	}
	return result, nil
}

// HSet stores a value in a hash field.
func (dc *InMemoryDataCache) HSet(ctx context.Context, key, field string, ent entity.Entity) (err error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.Set(ctx, hKey, ent)
}

// HSetRaw stores a raw value in a hash field.
func (dc *InMemoryDataCache) HSetRaw(ctx context.Context, key, field string, bytes []byte) (err error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.SetRaw(ctx, hKey, bytes)
}

// HSetNX stores a value in a hash field only if it does not exist.
func (dc *InMemoryDataCache) HSetNX(ctx context.Context, key, field string, ent entity.Entity) (bool, error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.SetNX(ctx, hKey, ent)
}

// HSetRawNX stores a raw value in a hash field only if it does not exist.
func (dc *InMemoryDataCache) HSetRawNX(ctx context.Context, key, field string, bytes []byte) (bool, error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.SetRawNX(ctx, hKey, bytes)
}

// HDel removes one or more fields from a hash.
func (dc *InMemoryDataCache) HDel(ctx context.Context, key string, fields ...string) (err error) {
	keys := make([]string, 0, len(fields))
	for _, field := range fields {
		keys = append(keys, fmt.Sprintf("%s@%s", key, field))
	}
	return dc.Del(ctx, keys...)
}

// HAdd stores a value in a hash field only if it does not exist.
func (dc *InMemoryDataCache) HAdd(ctx context.Context, key, field string, ent entity.Entity) (result bool, err error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.Add(ctx, hKey, ent, 0)
}

// HAddRaw stores a raw value in a hash field only if it does not exist.
func (dc *InMemoryDataCache) HAddRaw(ctx context.Context, key, field string, bytes []byte) (result bool, err error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.AddRaw(ctx, hKey, bytes, 0)
}

// HExists checks if a hash field exists.
func (dc *InMemoryDataCache) HExists(ctx context.Context, key, field string) (result bool, err error) {
	hKey := fmt.Sprintf("%s@%s", key, field)
	return dc.Exists(ctx, hKey)
}

// endregion

// region List actions ---------------------------------------------------------------------------------------------

// RPush appends one or more values to the right end of a list.
func (dc *InMemoryDataCache) RPush(ctx context.Context, key string, value ...entity.Entity) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	lst, ok := dc.lists[key]
	if !ok {
		lst = list.New()
		dc.lists[key] = lst
	}
	for _, val := range value {
		lst.PushBack(val)
	}
	return nil
}

// LPush prepends one or more values to the left end of a list.
func (dc *InMemoryDataCache) LPush(ctx context.Context, key string, value ...entity.Entity) (err error) {
	if err := checkContext(ctx); err != nil {
		return err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	lst, ok := dc.lists[key]
	if !ok {
		lst = list.New()
		dc.lists[key] = lst
	}
	for _, val := range value {
		lst.PushFront(val)
	}
	return nil
}

// RPop removes and returns the last element of a list.
func (dc *InMemoryDataCache) RPop(ctx context.Context, factory entity.EntityFactory, key string) (ent entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	return dc.rPopLocked(key)
}

func (dc *InMemoryDataCache) rPopLocked(key string) (entity.Entity, error) {
	lst, ok := dc.lists[key]
	if !ok {
		return nil, fmt.Errorf("list %s not exists", key)
	}
	e := lst.Back()
	if e == nil {
		return nil, fmt.Errorf("end of list")
	}
	ent, ok := e.Value.(entity.Entity)
	lst.Remove(e)
	if !ok {
		return nil, fmt.Errorf("value in list %s is not an entity", key)
	}
	return ent, nil
}

// LPop removes and returns the first element of a list.
func (dc *InMemoryDataCache) LPop(ctx context.Context, factory entity.EntityFactory, key string) (ent entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	dc.mu.Lock()
	defer dc.mu.Unlock()
	return dc.lPopLocked(key)
}

func (dc *InMemoryDataCache) lPopLocked(key string) (entity.Entity, error) {
	lst, ok := dc.lists[key]
	if !ok {
		return nil, fmt.Errorf("list %s not exists", key)
	}
	e := lst.Front()
	if e == nil {
		return nil, fmt.Errorf("end of list")
	}
	ent, ok := e.Value.(entity.Entity)
	lst.Remove(e)
	if !ok {
		return nil, fmt.Errorf("value in list %s is not an entity", key)
	}
	return ent, nil
}

// BRPop removes and returns the last element of a list, blocking if the list is empty.
func (dc *InMemoryDataCache) BRPop(ctx context.Context, factory entity.EntityFactory, timeout time.Duration, keys ...string) (key string, value entity.Entity, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if k, v, exists := dc.brPop(keys...); exists {
		return k, v, nil
	}
	if timeout <= 0 {
		return "", nil, fmt.Errorf("not exists")
	}

	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-ticker.C:
			if k, v, exists := dc.brPop(keys...); exists {
				return k, v, nil
			}
		case <-timer.C:
			return "", nil, fmt.Errorf("timeout")
		}
	}
}

// brPop is the internal implementation of BRPop.
func (dc *InMemoryDataCache) brPop(keys ...string) (key string, ent entity.Entity, exists bool) {
	dc.mu.Lock()
	defer dc.mu.Unlock()
	for _, k := range keys {
		if v, err := dc.rPopLocked(k); err == nil && v != nil {
			return k, v, true
		}
	}
	return "", nil, false
}

// BLPop removes and returns the first element of a list, blocking if the list is empty.
func (dc *InMemoryDataCache) BLPop(ctx context.Context, factory entity.EntityFactory, timeout time.Duration, keys ...string) (key string, ent entity.Entity, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if k, v, exists := dc.blPop(keys...); exists {
		return k, v, nil
	}
	if timeout <= 0 {
		return "", nil, fmt.Errorf("not exists")
	}

	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-ticker.C:
			if k, v, exists := dc.blPop(keys...); exists {
				return k, v, nil
			}
		case <-timer.C:
			return "", nil, fmt.Errorf("timeout")
		}
	}
}

// blPop is the internal implementation of BLPop.
func (dc *InMemoryDataCache) blPop(keys ...string) (key string, ent entity.Entity, exists bool) {
	dc.mu.Lock()
	defer dc.mu.Unlock()
	for _, k := range keys {
		if v, err := dc.lPopLocked(k); err == nil && v != nil {
			return k, v, true
		}
	}
	return "", nil, false
}

// LRange retrieves a range of elements from a list.
func (dc *InMemoryDataCache) LRange(ctx context.Context, factory entity.EntityFactory, key string, start, stop int64) (result []entity.Entity, err error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	dc.mu.RLock()
	defer dc.mu.RUnlock()

	lst, ok := dc.lists[key]
	if !ok {
		return nil, fmt.Errorf("key %s not found", key)
	}

	result = make([]entity.Entity, 0, lst.Len())
	index := int64(-1)
	for e := lst.Front(); e != nil; e = e.Next() {
		index++
		if index < start {
			continue
		}
		if stop > 0 && index > stop {
			break
		}
		if ent, ok := e.Value.(entity.Entity); ok {
			result = append(result, ent)
		}
	}
	return result, nil
}

// LLen returns the length of a list.
func (dc *InMemoryDataCache) LLen(ctx context.Context, key string) (result int64) {
	if err := checkContext(ctx); err != nil {
		return 0
	}
	dc.mu.RLock()
	defer dc.mu.RUnlock()
	if lst, ok := dc.lists[key]; ok {
		return int64(lst.Len())
	}
	return 0
}

// endregion

// region Locker actions -------------------------------------------------------------------------------------------

// ObtainLocker tries to obtain a new lock using a key with the given TTL.
func (dc *InMemoryDataCache) ObtainLocker(ctx context.Context, key string, ttl time.Duration) (ILocker, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("locker not supported in this implementation")
}

// endregion
