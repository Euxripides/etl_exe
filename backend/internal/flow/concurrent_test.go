package flow

import (
	"sync"
	"testing"
)

func TestDirectionStoreConcurrent(t *testing.T) {
	ds := NewDirectionStore("../../testdata/direction_aliases_test.json")

	var wg sync.WaitGroup
	const goroutines = 20

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				_ = ds.Normalize("in")
				_ = ds.Normalize("out")
				_ = ds.Normalize("进")
				_ = ds.Normalize("出")
				_ = ds.Normalize("贷款")
			}
		}(i)

		if i%5 == 0 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				_ = ds.SetAliases(map[string]string{
					"in":  "进",
					"out": "出",
				})
			}(i)
		}
	}

	wg.Wait()

	result := ds.Normalize("in")
	if result != "进" {
		t.Fatalf("Expected 进, got %s", result)
	}

	t.Log("DirectionStore concurrent test passed")
}

func TestDirectionPersistence(t *testing.T) {
	path := "../../testdata/direction_persist_test.json"
	ds := NewDirectionStore(path)

	// Save aliases
	err := ds.SetAliases(map[string]string{
		"in":  "进",
		"out": "出",
		"轉":  "出",
	})
	if err != nil {
		t.Fatalf("Failed to save aliases: %v", err)
	}

	// Create new store reading same file
	ds2 := NewDirectionStore(path)

	if ds2.Normalize("in") != "进" {
		t.Fatal("Alias 'in' not persisted")
	}
	if ds2.Normalize("out") != "出" {
		t.Fatal("Alias 'out' not persisted")
	}
	if ds2.Normalize("轉") != "出" {
		t.Fatal("Alias '轉' not persisted")
	}

	// Original should still work
	if ds.Normalize("in") != "进" {
		t.Fatal("Original store alias 'in' lost")
	}

	t.Log("Direction persistence test passed")
}
