package control

import "testing"

func TestOpenInitializesSQLiteControlStore(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	status := store.Status()
	if !status.OK {
		t.Fatalf("Status().OK = false, error = %s", status.Error)
	}
	if status.Path == "" {
		t.Fatal("Status().Path is empty")
	}
}
