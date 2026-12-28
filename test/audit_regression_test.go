package test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-yaaf/yaaf-common/config"
	"github.com/go-yaaf/yaaf-common/database"
	"github.com/go-yaaf/yaaf-common/entity"
	"github.com/go-yaaf/yaaf-common/files"
	"github.com/go-yaaf/yaaf-common/logger"
	"github.com/go-yaaf/yaaf-common/messaging"
	"github.com/go-yaaf/yaaf-common/rest"
	"github.com/go-yaaf/yaaf-common/utils"
	"github.com/go-yaaf/yaaf-common/utils/aggregator"
	"github.com/go-yaaf/yaaf-common/utils/binary"
	"github.com/go-yaaf/yaaf-common/utils/cache"
	"github.com/go-yaaf/yaaf-common/utils/collections"
	"github.com/go-yaaf/yaaf-common/utils/mail"
	"github.com/go-yaaf/yaaf-common/utils/nanoid"
	"github.com/go-yaaf/yaaf-common/utils/pool"
)

type auditUser struct {
	entity.BaseEntity
	Name  string   `json:"name"`
	Age   int      `json:"age"`
	Flags int      `json:"flags"`
	Tags  []string `json:"tags"`
}

func (u *auditUser) TABLE() string { return "audit_user" }
func newAuditUser() entity.Entity  { return &auditUser{} }

type nopWriteCloser struct {
	bytes.Buffer
}

func (n *nopWriteCloser) Close() error { return nil }

type intTask struct {
	val int
}

func (t intTask) Run() int { return t.val * 2 }

func TestAuditConfigConcurrencyAndInt64Fallback(t *testing.T) {
	cfg := config.Get()
	cfg.AddConfigVar("AUDIT_BAD_INT64", "not-a-number")
	if got := cfg.GetInt64ParamValueOrDefault("AUDIT_BAD_INT64", 42); got != 42 {
		t.Fatalf("expected default 42 for invalid int64, got %d", got)
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := "AUDIT_CONC_" + strconv.Itoa(id)
			for j := 0; j < 50; j++ {
				cfg.AddConfigVar(key, strconv.Itoa(j))
				_ = cfg.GetAllVars()
				_ = cfg.GetAllKeysSorted()
				_ = cfg.GetIntParamValueOrDefault(key, -1)
				_ = cfg.GetStringParamValueOrDefault(key, "")
				_ = cfg.GetBoolParamValueOrDefault(key, false)
			}
		}(i)
	}
	wg.Wait()
}

func TestAuditLoggerConcurrency(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if id%2 == 0 {
					logger.SetLevel("ERROR")
					logger.EnableJsonFormat(j%2 == 0)
					logger.SetTimeLayout("2006-01-02T15:04:05")
					logger.EnableCaller(j%3 == 0)
				} else {
					logger.Debug("debug %d %d", id, j)
					logger.Info("info %d %d", id, j)
				}
			}
		}(i)
	}
	wg.Wait()
	logger.SetLevel("INFO")
	logger.EnableJsonFormat(true)
	logger.EnableCaller(false)
}

func TestAuditEntitySecurityAndOverflow(t *testing.T) {
	// Must not panic or interpret Go template directives
	if out := entity.ConvertISO8601Format("{{.V1}}"); out != "{{.V1}}" {
		t.Fatalf("unexpected template rewrite: %q", out)
	}
	// Unclosed template syntax must not panic (still undergoes literal token replacement)
	if out := entity.ConvertISO8601Format("{{invalid"); out == "" {
		t.Fatalf("unexpected empty output for unclosed template syntax")
	}

	ts := entity.GetTimestamp(2025, 6, 15, 10, 20, 30)
	if got := ts.LocalString("YYYY-MM-DD HH:mm:ss", "UTC"); got != "2025-06-15 10:20:30" {
		t.Fatalf("unexpected formatted timestamp: %q", got)
	}

	// Year 5000 must not overflow int64 UnixNano
	tf := entity.GetTimeFrameOf(0, 0, 0)
	if tf.To.Time().Year() != 5000 {
		t.Fatalf("expected year 5000, got %d", tf.To.Time().Year())
	}

	// SimpleEntity with nil interface value must not panic
	se := &entity.SimpleEntity[any]{Value: nil}
	_ = se.NAME()

	// Concurrent NanoID generation
	seen := sync.Map{}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				id := entity.NanoID()
				if len(id) != 21 {
					t.Errorf("expected NanoID length 21, got %d (%q)", len(id), id)
				}
				if _, loaded := seen.LoadOrStore(id, struct{}{}); loaded {
					t.Errorf("duplicate NanoID generated: %q", id)
				}
			}
		}()
	}
	wg.Wait()
}

func TestAuditFilesSecurityAndEdgeCases(t *testing.T) {
	ctx := context.Background()

	// ParseUri with dot in directory and no file extension must not panic
	schema, dir, file, ext, err := files.ParseUri("file:///tmp/dir.with.dot/noext")
	if err != nil {
		t.Fatalf("ParseUri failed: %v", err)
	}
	if schema != "file" || dir != "/tmp/dir.with.dot" || file != "noext" || ext != "" {
		t.Fatalf("unexpected ParseUri result: %q %q %q %q", schema, dir, file, ext)
	}

	if got := files.CombineUri("file:///tmp/", "sub/", "file.txt"); got != "file:///tmp/sub/file.txt" {
		t.Fatalf("unexpected CombineUri: %q", got)
	}

	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "sample.txt")
	lf := files.NewLocalFile("file://" + filePath)
	if _, err := lf.WriteAll(ctx, []byte("hello")); err != nil {
		t.Fatalf("WriteAll failed: %v", err)
	}
	info, err := os.Stat(filePath)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if info.Mode().Perm()&0111 != 0 {
		t.Fatalf("expected no execute bits on written file, got %o", info.Mode().Perm())
	}
	if !lf.Exists(ctx) {
		t.Fatalf("expected file to exist")
	}

	// Open handle and rename (must close handle cleanly)
	buf := make([]byte, 5)
	if _, err := lf.Read(buf); err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	newPath, err := lf.Rename(ctx, "{{path}}/{{file}}_renamed.{{ext}}")
	if err != nil {
		t.Fatalf("Rename failed: %v", err)
	}
	defer lf.Close()
	if !strings.HasSuffix(newPath, "sample_renamed.txt") {
		t.Fatalf("unexpected renamed path: %q", newPath)
	}

	// Path traversal prevention in LocalFileStore
	store := files.NewLocalFileStore("file://" + tmpDir)
	if store.Exists(ctx, "../../etc/passwd") {
		t.Fatalf("expected traversal Exists to return false")
	}
	if err := store.Delete(ctx, "../../etc/passwd"); err == nil {
		t.Fatalf("expected traversal Delete to fail")
	}
	outsideFile := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("x"), 0644); err != nil {
		t.Fatalf("failed to create outside file: %v", err)
	}
	if store.Exists(ctx, "file://"+outsideFile) {
		t.Fatalf("expected external file:// Exists to return false")
	}
	if err := store.Delete(ctx, "file://"+outsideFile); err == nil {
		t.Fatalf("expected external file:// Delete to fail")
	}
	if !store.Exists(ctx, "sample_renamed.txt") {
		t.Fatalf("expected in-root relative Exists to return true")
	}

	// Cancelled context check on LocalFileStore
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := store.Apply(cancelledCtx, ".*", func(string) {}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from store.Apply, got %v", err)
	}

	// HttpFile operations against httptest.Server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte("payload"))
		}
	}))
	defer srv.Close()

	hf := files.NewHttpFile(srv.URL + "/item")
	if !hf.Exists(ctx) {
		t.Fatalf("expected HttpFile.Exists true")
	}
	data, err := hf.ReadAll(ctx)
	if err != nil || string(data) != "payload" {
		t.Fatalf("HttpFile.ReadAll got %q, err=%v", data, err)
	}
	if _, err := hf.ReadAll(cancelledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from HttpFile.ReadAll, got %v", err)
	}
	if n, err := hf.WriteAll(ctx, []byte("abc")); err != nil || n != 3 {
		t.Fatalf("HttpFile.WriteAll got n=%d, err=%v", n, err)
	}
	if err := hf.Delete(ctx); err != nil {
		t.Fatalf("HttpFile.Delete err=%v", err)
	}
	dst := &nopWriteCloser{}
	if n, err := hf.Copy(ctx, dst); err != nil || n != 7 || dst.String() != "payload" {
		t.Fatalf("HttpFile.Copy got n=%d, body=%q, err=%v", n, dst.String(), err)
	}
}

func TestAuditDatabaseAndDatastore(t *testing.T) {
	ctx := context.Background()
	db, err := database.NewInMemoryDatabase()
	if err != nil {
		t.Fatalf("NewInMemoryDatabase failed: %v", err)
	}
	defer db.Close()

	baseTS := entity.GetTimestamp(2025, 1, 1, 0, 0, 0)
	users := []entity.Entity{
		&auditUser{BaseEntity: entity.BaseEntity{Id: "1", CreatedOn: baseTS}, Name: "alice", Age: 25, Flags: 1 | 4, Tags: []string{"admin", "go"}},
		&auditUser{BaseEntity: entity.BaseEntity{Id: "2", CreatedOn: baseTS.Add(time.Hour)}, Name: "bob", Age: 35, Flags: 2, Tags: []string{"ops"}},
		&auditUser{BaseEntity: entity.BaseEntity{Id: "3", CreatedOn: baseTS.Add(2 * time.Hour)}, Name: "carol", Age: 45, Flags: 4, Tags: []string{"go"}},
	}
	if n, err := db.BulkInsert(ctx, users); err != nil || n != 3 {
		t.Fatalf("BulkInsert got n=%d, err=%v", n, err)
	}

	// Cancelled context check
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := db.Get(cancelledCtx, newAuditUser, "1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from db.Get, got %v", err)
	}
	if _, _, err := db.Query(newAuditUser).Find(cancelledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from Query.Find, got %v", err)
	}

	// MatchAny must actually apply OR logic
	res, total, err := db.Query(newAuditUser).
		MatchAny(database.F("name").Eq("alice"), database.F("name").Eq("carol")).
		Find(ctx)
	if err != nil || total != 2 || len(res) != 2 {
		t.Fatalf("MatchAny expected 2, got total=%d len=%d err=%v", total, len(res), err)
	}

	// Repeated Count + Find with Range must work on JSON float64 timestamps
	q := db.Query(newAuditUser).Range("createdOn", baseTS, baseTS.Add(time.Hour))
	if c1, err := q.Count(ctx); err != nil || c1 != 2 {
		t.Fatalf("Count #1 expected 2, got %d err=%v", c1, err)
	}
	if c2, err := q.Count(ctx); err != nil || c2 != 2 {
		t.Fatalf("Count #2 expected 2, got %d err=%v", c2, err)
	}
	if out, total, err := q.Find(ctx); err != nil || total != 2 || len(out) != 2 {
		t.Fatalf("Range Find expected 2, got total=%d len=%d err=%v", total, len(out), err)
	}

	// Contains on JSON-unmarshalled []any
	if c, err := db.Query(newAuditUser).Filter(database.F("tags").Contains("go")).Count(ctx); err != nil || c != 2 {
		t.Fatalf("Contains expected 2, got %d err=%v", c, err)
	}

	// WithFlag on JSON float64
	if c, err := db.Query(newAuditUser).Filter(database.F("flags").WithFlag(4)).Count(ctx); err != nil || c != 2 {
		t.Fatalf("WithFlag expected 2, got %d err=%v", c, err)
	}

	// Negative index guard
	if got := database.F("x").Eq("y").GetStringValue(-1); got != "" {
		t.Fatalf("expected empty string for negative index, got %q", got)
	}

	// Concurrent CRUD on InMemoryDatabase & InMemoryDatastore
	ds, err := database.NewInMemoryDatastore()
	if err != nil {
		t.Fatalf("NewInMemoryDatastore failed: %v", err)
	}
	defer ds.Close()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			uid := fmt.Sprintf("c-%d", id)
			u := &auditUser{BaseEntity: entity.BaseEntity{Id: uid, CreatedOn: baseTS}, Name: uid, Age: id}
			_, _ = db.Upsert(ctx, u)
			_, _ = db.Get(ctx, newAuditUser, uid)
			_, _, _ = db.Query(newAuditUser).Find(ctx)
			_, _ = ds.Upsert(ctx, u)
			_, _ = ds.Get(ctx, newAuditUser, uid)
			_, _, _ = ds.Query(newAuditUser).MatchAny(database.F("name").Eq(uid)).Find(ctx)
		}(i)
	}
	wg.Wait()
}

func TestAuditDataCacheConcurrency(t *testing.T) {
	ctx := context.Background()
	dc, err := database.NewInMemoryDataCache()
	if err != nil {
		t.Fatalf("NewInMemoryDataCache failed: %v", err)
	}
	defer dc.Close()

	u := &auditUser{BaseEntity: entity.BaseEntity{Id: "1"}, Name: "alice"}
	if ok, err := dc.SetNX(ctx, "nx", u); err != nil || !ok {
		t.Fatalf("first SetNX expected true, got %v err=%v", ok, err)
	}
	if ok, err := dc.SetNX(ctx, "nx", u); err != nil || ok {
		t.Fatalf("second SetNX expected false, got %v err=%v", ok, err)
	}
	if err := dc.Rename(ctx, "nx", "nx2"); err != nil {
		t.Fatalf("Rename failed: %v", err)
	}
	if err := dc.HSet(ctx, "h.prefix", "f1", u); err != nil {
		t.Fatalf("HSet failed: %v", err)
	}
	if err := dc.Set(ctx, "hXprefix@f1", u); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	// Hash lookup must quote regex metacharacters
	hm, err := dc.HGetAll(ctx, newAuditUser, "h.prefix")
	if err != nil || len(hm) != 1 {
		t.Fatalf("HGetAll expected 1 exact match, got %d err=%v", len(hm), err)
	}

	// BRPop immediate, timeout & context cancellation
	if err := dc.RPush(ctx, "q", u); err != nil {
		t.Fatalf("RPush failed: %v", err)
	}
	if k, ent, err := dc.BRPop(ctx, newAuditUser, 100*time.Millisecond, "q"); err != nil || k != "q" || ent.ID() != "1" {
		t.Fatalf("BRPop got k=%q ent=%v err=%v", k, ent, err)
	}
	if _, _, err := dc.BLPop(ctx, newAuditUser, 20*time.Millisecond, "q"); err == nil {
		t.Fatalf("expected BLPop timeout error")
	}
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := dc.BRPop(cancelledCtx, newAuditUser, time.Second, "empty"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from BRPop, got %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("k-%d", id)
			for j := 0; j < 20; j++ {
				_ = dc.RPush(ctx, "shared", u)
				_, _ = dc.RPop(ctx, newAuditUser, "shared")
				_ = dc.LLen(ctx, "shared")
				_, _ = dc.LRange(ctx, newAuditUser, "shared", 0, 5)
				_ = dc.Set(ctx, key, u)
				_, _ = dc.Get(ctx, newAuditUser, key)
				_, _, _ = dc.Scan(ctx, 0, "k-.*", 0)
			}
		}(i)
	}
	wg.Wait()
}

func TestAuditMessaging(t *testing.T) {
	ctx := context.Background()
	msg := messaging.GetMessage("t", "hello")
	if msg.Payload() != "hello" {
		t.Fatalf("expected Message.Payload() to return 'hello', got %#v", msg.Payload())
	}

	bus, err := messaging.NewInMemoryMessageBus()
	if err != nil {
		t.Fatalf("NewInMemoryMessageBus failed: %v", err)
	}
	defer bus.Close()

	var received atomic.Int32
	done := make(chan struct{})
	subID, err := bus.Subscribe(ctx, "s", messaging.NewMessage[string], func(m messaging.IMessage) bool {
		if m.Payload() == "ping" {
			_ = bus.Publish(ctx, messaging.GetMessage("pong", "ok"))
		}
		if m.Topic() == "pong" && received.Add(1) == 1 {
			close(done)
		}
		return true
	}, "ping", "pong")
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}

	if err := bus.Publish(ctx, messaging.GetMessage("ping", "ping")); err != nil {
		t.Fatalf("Publish failed: %v", err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for re-entrant publish delivery")
	}

	if !bus.Unsubscribe(ctx, subID) {
		t.Fatalf("expected Unsubscribe to return true")
	}
	if bus.Unsubscribe(ctx, subID) {
		t.Fatalf("expected second Unsubscribe to return false")
	}

	// Pop context cancellation
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := bus.Pop(cancelledCtx, messaging.NewMessage[string], time.Second, "empty"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from bus.Pop, got %v", err)
	}

	// Push/Pop wake-up
	go func() {
		time.Sleep(10 * time.Millisecond)
		_ = bus.Push(ctx, messaging.GetMessage("jobs", "work"))
	}()
	popped, err := bus.Pop(ctx, messaging.NewMessage[string], time.Second, "jobs")
	if err != nil || popped.Payload() != "work" {
		t.Fatalf("Pop got %v err=%v", popped, err)
	}
}

func TestAuditRestAndUtils(t *testing.T) {
	// Zero/negative page size must not divide by zero
	resp := rest.NewEntitiesResponse([]*auditUser{}, 0, -5, 10)
	if resp.Size != 1 || resp.Pages != 10 {
		t.Fatalf("unexpected EntitiesResponse: %+v", resp)
	}

	// RecoverOne / RecoverAny must not panic on normal return
	errSentinel := errors.New("boom")
	func() {
		defer utils.RecoverOne(errSentinel, func(v any) {
			t.Fatalf("unexpected recovery callback: %v", v)
		})
	}()
	func() {
		defer utils.RecoverAny([]error{errSentinel}, func(v any) {
			t.Fatalf("unexpected recovery callback: %v", v)
		})
	}()
	var recovered bool
	func() {
		defer utils.RecoverOne(errSentinel, func(v any) {
			recovered = true
		})
		panic(fmt.Errorf("wrapped: %w", errSentinel))
	}()
	if !recovered {
		t.Fatalf("expected RecoverOne to match wrapped sentinel via errors.Is")
	}

	// CalculateInterval bug fix check
	base := entity.GetTimestamp(2025, 1, 1, 0, 0, 0)
	if _, _, iv := utils.CalculateInterval(base, base.Add(30*time.Minute)); iv != time.Minute {
		t.Fatalf("expected minute interval, got %v", iv)
	}
	if _, _, iv := utils.CalculateInterval(base, base.Add(6*time.Hour)); iv != time.Hour {
		t.Fatalf("expected hour interval, got %v", iv)
	}
	if _, _, iv := utils.CalculateInterval(base, base.Add(10*24*time.Hour)); iv != 24*time.Hour {
		t.Fatalf("expected day interval, got %v", iv)
	}

	// HistogramTimeSeries
	hist := map[entity.Timestamp]entity.Tuple[int64, float64]{
		base.Add(2 * time.Minute): {Key: 3, Value: 9.5},
	}
	hs := utils.HistogramTimeSeries("h", base, base.Add(5*time.Minute), time.Minute, hist)
	if hs.Values[2].Value != 9.5 {
		t.Fatalf("expected histogram value 9.5 at index 2, got %v", hs.Values[2].Value)
	}

	// Hash matches stdlib fnv.New32a
	for _, s := range []string{"", "a", "hello world", "yaaf-common"} {
		h := fnv.New32a()
		_, _ = h.Write([]byte(s))
		if got, want := utils.HashUtils().Hash(s), h.Sum32(); got != want {
			t.Fatalf("Hash(%q) = %d, want %d", s, got, want)
		}
	}

	// Docker container name validation
	c := utils.DockerUtils().CreateContainer("alpine").Name("-invalid")
	if err := c.Run(); err == nil {
		t.Fatalf("expected invalid container name error")
	}

	// HttpUtils must not mutate headers map when extracting URL basic auth
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	headers := map[string]string{"X-Test": "1"}
	u := utils.HttpUtils().New(http.MethodGet, strings.Replace(srv.URL, "http://", "http://user:pass@", 1)).WithHeaders(headers)
	res, err := u.Send()
	if err != nil {
		t.Fatalf("HttpUtils.Send failed: %v", err)
	}
	_ = res.Body.Close()
	if _, mutated := headers["Authorization"]; mutated {
		t.Fatalf("expected HttpUtils.Send not to mutate caller headers map")
	}
}

func TestAuditBinaryAndIPConvert(t *testing.T) {
	w := binary.NewWriter()
	w.Int(42).Int64(-99).Float64(3.14).String("hello").
		IntArray([]int{1, 2, 3}).StringArray([]string{"a", "bb"}).
		IP("10.0.0.1").IP("2001:db8::1").Timestamp(entity.Timestamp(12345))
	data := w.GetBytes()
	if w.Written() != int64(len(data)) {
		t.Fatalf("Written() = %d, want %d", w.Written(), len(data))
	}

	r := binary.NewReader(data)
	if v, err := r.Int(); err != nil || v != 42 {
		t.Fatalf("Int got %v err=%v", v, err)
	}
	if v, err := r.Int64(); err != nil || v != -99 {
		t.Fatalf("Int64 got %v err=%v", v, err)
	}
	if v, err := r.Float64(); err != nil || v != 3.14 {
		t.Fatalf("Float64 got %v err=%v", v, err)
	}
	if v, err := r.String(); err != nil || v != "hello" {
		t.Fatalf("String got %q err=%v", v, err)
	}
	if v, err := r.IntArray(); err != nil || len(v) != 3 || v[2] != 3 {
		t.Fatalf("IntArray got %v err=%v", v, err)
	}
	if v, err := r.StringArray(); err != nil || len(v) != 2 || v[1] != "bb" {
		t.Fatalf("StringArray got %v err=%v", v, err)
	}
	if v, err := r.IP(); err != nil || v != "10.0.0.1" {
		t.Fatalf("IPv4 got %q err=%v", v, err)
	}
	if v, err := r.IP(); err != nil || v != "2001:db8::1" {
		t.Fatalf("IPv6 got %q err=%v", v, err)
	}
	if v, err := r.Timestamp(); err != nil || v != 12345 {
		t.Fatalf("Timestamp got %v err=%v", v, err)
	}

	// Oversized length must be rejected instead of OOM/panic
	bad := binary.NewWriter().Int(1_000_000).GetBytes()
	if _, err := binary.NewReader(bad).Object(); err == nil {
		t.Fatalf("expected error for oversized Object length")
	}
	if _, err := binary.NewReader(bad).IntArray(); err == nil {
		t.Fatalf("expected error for oversized IntArray length")
	}

	// Truncated IP must return non-nil error (0x80 sets varint continuation bit with no following byte)
	if _, err := binary.NewReader([]byte{4, 0x80}).IP(); err == nil {
		t.Fatalf("expected error for truncated IPv4")
	}
	if _, err := binary.NewReader([]byte{6, 1}).IP(); err == nil {
		t.Fatalf("expected error for truncated IPv6")
	}

	// Nil net.IP must not panic
	if _, err := binary.IPv6ToInt(nil); !errors.Is(err, binary.ErrNotIPv6Address) {
		t.Fatalf("expected ErrNotIPv6Address, got %v", err)
	}
	ip6 := binary.IntToIPv6(1, 2)
	hiLo, err := binary.IPv6ToInt(ip6)
	if err != nil || hiLo != [2]uint64{1, 2} {
		t.Fatalf("IntToIPv6/IPv6ToInt round-trip got %v err=%v", hiLo, err)
	}
	if got := binary.IntToIPv4(0x7f000001).String(); got != net.IPv4(127, 0, 0, 1).String() {
		t.Fatalf("IntToIPv4 got %q", got)
	}
}

func TestAuditNanoIDPoolAggregatorCacheCollectionsMail(t *testing.T) {
	ctx := context.Background()

	// nanoid lengths 2-4 and Unicode alphabet must terminate cleanly without panic
	for _, length := range []int{2, 3, 4} {
		ga, err := nanoid.CustomASCII("abc", length)
		if err != nil {
			t.Fatalf("CustomASCII(%d) err=%v", length, err)
		}
		if id := ga(); len(id) != length {
			t.Fatalf("CustomASCII(%d) got %q", length, id)
		}
		gu, err := nanoid.CustomUnicode("αβγ", length)
		if err != nil {
			t.Fatalf("CustomUnicode(%d) err=%v", length, err)
		}
		if id := gu(); len([]rune(id)) != length {
			t.Fatalf("CustomUnicode(%d) got %q", length, id)
		}
	}
	if _, err := nanoid.CustomASCII("", 5); err == nil {
		t.Fatalf("expected empty alphabet error")
	}

	// Pool & Parallel under -race
	var sum atomic.Int64
	wp := pool.NewWorkerPool[int](4, 16)
	if err := wp.Start(func(v int) { sum.Add(int64(v)) }); err != nil {
		t.Fatalf("WorkerPool.Start failed: %v", err)
	}
	for i := 1; i <= 10; i++ {
		wp.Submit(intTask{val: i})
	}
	wp.Enqueue(intTask{val: 11})
	wp.EnqueueWithTimeout(intTask{val: 12}, 50*time.Millisecond)
	wp.Stop()
	wp.Stop() // idempotent

	var psum atomic.Int64
	pp := pool.NewParallel[int](4, 16)
	if err := pp.Start(func(v int) { psum.Add(int64(v)) }); err != nil {
		t.Fatalf("Parallel.Start failed: %v", err)
	}
	for i := 1; i <= 10; i++ {
		pp.Submit(i)
	}
	pp.WaitAll()
	pp.WaitAll() // idempotent

	// Aggregator concurrency
	agg := aggregator.NewAggregator[int](3, 25*time.Millisecond)
	var aggCount atomic.Int32
	agg.SetBulkCallback(func(b []int) { aggCount.Add(int32(len(b))) })
	agg.SetTimeoutCallback(func(b []int) { aggCount.Add(int32(len(b))) })
	for i := 0; i < 7; i++ {
		agg.Add(i)
	}
	time.Sleep(60 * time.Millisecond)
	agg.Close()
	agg.Close()

	// cache concurrency and ItemNotExpire
	c1 := cache.NewTtlCache[string, int]()
	defer c1.Close()
	c1.SetWithTTL("forever", 1, cache.ItemNotExpire)
	c1.SetWithTTL("temp", 2, 20*time.Millisecond)
	c1.SetTTL(50 * time.Millisecond)
	c1.Range(func(k string, v int) bool { return true })
	time.Sleep(35 * time.Millisecond)
	if _, ok := c1.Get("forever"); !ok {
		t.Fatalf("expected ItemNotExpire item to remain in cache")
	}

	// Queue ring buffer wrap-around
	q := collections.NewQueue[int]()
	for i := 0; i < 100; i++ {
		q.Push(i)
		if v, ok := q.Pop(); !ok || v != i {
			t.Fatalf("Queue got %d ok=%v, want %d", v, ok, i)
		}
	}

	// Stack.PopMany negative count and isolation from subsequent Push
	st := collections.NewStack[int]()
	st.Push(1)
	st.Push(2)
	st.Push(3)
	if _, ok := st.PopMany(-1); ok {
		t.Fatalf("expected PopMany(-1) to return false")
	}
	popped, ok := st.PopMany(2)
	if !ok || popped[0] != 2 || popped[1] != 3 {
		t.Fatalf("unexpected PopMany: %v ok=%v", popped, ok)
	}
	st.Push(99)
	if popped[0] != 2 || popped[1] != 3 {
		t.Fatalf("PopMany slice mutated by subsequent Push: %v", popped)
	}

	// Collections helpers
	if got := collections.JoinN([]int{1, 2, 3}, ","); got != "1,2,3" {
		t.Fatalf("JoinN got %q", got)
	}
	if got := collections.Distinct([]int{1, 2, 1, 3}); len(got) != 3 {
		t.Fatalf("Distinct got %v", got)
	}
	if got := collections.Intersect([]int{1, 2, 3}, []int{2, 3, 4}); len(got) != 2 {
		t.Fatalf("Intersect got %v", got)
	}
	lt := collections.LookupTable[int]{"a": 1}
	lt.Clear()
	if lt.Len() != 0 {
		t.Fatalf("LookupTable.Clear left %d items", lt.Len())
	}

	// MailConfig.SetHeader on zero-value struct & HTTP mail send
	mc := &mail.MailConfig{}
	mc.SetHeader("X-Key", "val")

	mailSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer mailSrv.Close()
	client, err := mail.NewMailConfig(mailSrv.URL).WithUser("u").SetHeader("X-Api", "k").CreateClient()
	if err != nil {
		t.Fatalf("CreateClient failed: %v", err)
	}
	msg := client.CreateTextMessage().From("a@b.com").AddTo("c@d.com").Subject("s").Body("b")
	if err := msg.Send(ctx); err != nil {
		t.Fatalf("HTTP mail Send failed: %v", err)
	}
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := msg.Send(cancelledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from mail Send, got %v", err)
	}
}

func TestAuditV13Improvements(t *testing.T) {
	// HashSHA256 matches crypto/sha256 + base64.RawStdEncoding
	sum := sha256.Sum256([]byte("yaaf-common"))
	wantHash := base64.RawStdEncoding.EncodeToString(sum[:])
	if got := utils.HashUtils().HashSHA256("yaaf-common"); got != wantHash {
		t.Fatalf("HashSHA256 = %q, want %q", got, wantHash)
	}

	// Config constant typo fixes + legacy env fallback + renamed accessors
	if config.CfgPubSubMaxOutstandingBytes != "PUBSUB_MAX_OUTSTANDING_BYTES" {
		t.Fatalf("unexpected CfgPubSubMaxOutstandingBytes: %q", config.CfgPubSubMaxOutstandingBytes)
	}
	if config.CfgBigQueryBatchTimeoutSec != "BQ_BATCH_TIMEOUT" {
		t.Fatalf("unexpected CfgBigQueryBatchTimeoutSec: %q", config.CfgBigQueryBatchTimeoutSec)
	}
	if config.CfgBigQueryBatchTimeouSec != config.CfgBigQueryBatchTimeoutSec {
		t.Fatalf("expected deprecated CfgBigQueryBatchTimeouSec alias to match")
	}

	cfg := config.Get()
	t.Setenv("PUBSUB_MAX_OUTSTANDING_BYTES", "")
	t.Setenv("PUSUB_MAX_OUTSTANDING_BYTES", "12345")
	cfg.ScanEnvVariables()
	if got := cfg.PubSubMaxOutstandingBytes(); got != 12345 {
		t.Fatalf("expected legacy env fallback 12345, got %d", got)
	}
	if got := cfg.BigQueryBatchTimeoutSec(); got != config.DefaultBqBatchTimeoutSec {
		t.Fatalf("BigQueryBatchTimeoutSec() = %d, want %d", got, config.DefaultBqBatchTimeoutSec)
	}
	if got := cfg.WsKeepAliveInterval(); got != -1 {
		t.Fatalf("WsKeepAliveInterval() = %d, want -1", got)
	}

	// HttpUtils default timeout and SendContext cancellation
	hu := utils.HttpUtils()
	if hu.TimeoutSec != 30 {
		t.Fatalf("expected default TimeoutSec 30, got %d", hu.TimeoutSec)
	}
	if hu.WithTimeout(0).TimeoutSec != 0 {
		t.Fatalf("expected WithTimeout(0) to set TimeoutSec to 0")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := utils.HttpUtils().New(http.MethodGet, "http://127.0.0.1:1").SendContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled error, got %v", err)
	}

	// LocalTime.Add calendar rollover (year/month/day/hour)
	lt := entity.LocalTime(20251231233000)
	if got := lt.Add(time.Hour); got != entity.LocalTime(20260101003000) {
		t.Fatalf("LocalTime.Add rollover = %d, want 20260101003000", got)
	}
}
