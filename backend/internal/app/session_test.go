package app

import (
	"sync"
	"testing"
)

func TestSessionStoreConcurrent(t *testing.T) {
	store := &SessionStore{sessions: make(map[string]*FlowSession)}

	sessionID := "test-concurrent-session"

	store.Set(sessionID, &FlowSession{
		ID:        sessionID,
		Files:     []string{"test.csv"},
		Columns:   []string{"交易时间", "交易金额", "收支方向"},
		TotalRows: 100,
	})

	var wg sync.WaitGroup
	const goroutines = 50

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				fs, ok := store.Get(sessionID)
				if !ok || fs == nil {
					panic("Get returned nil/not found under concurrent access")
				}
			}
		}(i)

		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				list := store.List()
				_ = len(list)
			}
		}(i)

		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				store.Set(sessionID, &FlowSession{
					ID:        sessionID,
					Files:     []string{"test.csv"},
					Columns:   []string{"交易时间", "交易金额", "收支方向"},
					TotalRows: 100 + idx,
				})
			}
		}(i)

		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			newID := "concurrent-new-" + string(rune('A'+idx%26))
			store.Set(newID, &FlowSession{
				ID:        newID,
				Columns:   []string{"交易时间"},
				TotalRows: idx,
			})
		}(i)

		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			store.Delete("concurrent-temp-" + string(rune('A'+idx%26)))
		}(i)
	}

	wg.Wait()

	fs, ok := store.Get(sessionID)
	if !ok {
		t.Fatal("Main session lost after concurrent access")
	}
	if fs.Columns == nil || len(fs.Columns) == 0 {
		t.Fatal("Session data corrupted after concurrent access")
	}

	all := store.List()
	if len(all) == 0 {
		t.Fatal("List returned empty after concurrent access")
	}

	t.Logf("Concurrent session test passed (%d sessions)", len(all))
}
