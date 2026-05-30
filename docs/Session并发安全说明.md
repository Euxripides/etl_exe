# Session 并发安全说明

## 架构变更

### 改动前
```go
type Handler struct {
    sessions      map[string]*flow.ImportSession  // 无锁
    flowSessions  map[string]*FlowSession         // 无锁
}
```
- 两个互相独立的 session map
- 均无 mutex 保护
- 并发请求下可能导致 `fatal error: concurrent map read and map write`

### 改动后
```go
type SessionStore struct {
    mu       sync.RWMutex
    sessions map[string]*FlowSession
}

type Handler struct {
    store *SessionStore
}
```
- 统一为一个 SessionStore
- `sync.RWMutex` 保护所有读写操作
- 所有 handler（旧版和 flow 新版）共用同一个 store

## 并发操作保障

| 操作 | 锁类型 | 说明 |
|---|---|---|
| `Get(id)` | RLock | 读取单个 session |
| `List()` | RLock | 列出所有 sessions |
| `Set(id, fs)` | Lock | 写入/更新 session |
| `Delete(id)` | Lock | 删除 session |

## 受保护的执行路径

- `POST /api/files/upload` → `store.Set()`
- `POST /api/files/import` → `store.Get()`
- `POST /api/flow/import` → `store.Set()`
- `POST /api/flow/build` → `store.Get()` + `store.Set()`
- `POST /api/flow/values` → `store.Get()`
- `POST /api/flow/edge-detail/imported` → `store.Get()`
- `POST /api/flow/direction-check` → `store.Get()`
- `GET /api/flow/history` → `store.List()`
- `GET /api/flow/history/:jobId` → `store.Get()`
- `GET /api/flow/edge-detail` → `store.Get()`

## 并发测试结果

```
=== RUN   TestSessionStoreConcurrent
    session_test.go:90: Concurrent session test passed (27 sessions)
--- PASS: TestSessionStoreConcurrent (0.00s)
```

测试场景：50 goroutines 并发执行 Get/List/Set/Delete 操作，无 data race、无 panic、无数据丢失。
