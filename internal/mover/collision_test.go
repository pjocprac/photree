package mover

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func slotFor(root, name string) DestinationSlot {
	return BuildSlot(root, time.Date(2025, 3, 14, 12, 0, 0, 0, time.Local), name, GranularityDay)
}

func TestCollisionResolver_NoConflict(t *testing.T) {
	root := t.TempDir()
	incoming := filepath.Join(root, "incoming.jpg")
	must(t, os.WriteFile(incoming, []byte("hi"), 0644))

	slot := slotFor(root, "IMG_1234.jpg")
	must(t, os.MkdirAll(slot.DirPath(), 0755))

	r := NewCollisionResolver()
	res, err := r.AllocateName(slot, incoming)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsDuplicate {
		t.Error("should not be duplicate")
	}
	if res.FinalName != "IMG_1234.jpg" {
		t.Errorf("final name: got %q", res.FinalName)
	}
}

func TestCollisionResolver_Duplicate(t *testing.T) {
	root := t.TempDir()
	content := []byte("same content")
	incoming := filepath.Join(root, "incoming.jpg")
	must(t, os.WriteFile(incoming, content, 0644))

	slot := slotFor(root, "IMG_1234.jpg")
	must(t, os.MkdirAll(slot.DirPath(), 0755))
	must(t, os.WriteFile(slot.FullPath(), content, 0644))

	r := NewCollisionResolver()
	res, err := r.AllocateName(slot, incoming)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsDuplicate {
		t.Error("expected duplicate")
	}
}

func TestCollisionResolver_DifferentContent(t *testing.T) {
	root := t.TempDir()
	incoming := filepath.Join(root, "incoming.jpg")
	must(t, os.WriteFile(incoming, []byte("incoming"), 0644))

	slot := slotFor(root, "IMG_1234.jpg")
	must(t, os.MkdirAll(slot.DirPath(), 0755))
	must(t, os.WriteFile(slot.FullPath(), []byte("existing"), 0644))

	r := NewCollisionResolver()
	res, err := r.AllocateName(slot, incoming)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsDuplicate {
		t.Error("should not be duplicate")
	}
	if res.FinalName != "IMG_1234-2.jpg" {
		t.Errorf("final name: got %q want IMG_1234-2.jpg", res.FinalName)
	}
}

func TestCollisionResolver_SuffixChain(t *testing.T) {
	root := t.TempDir()
	incoming := filepath.Join(root, "incoming.jpg")
	must(t, os.WriteFile(incoming, []byte("new"), 0644))

	slot := slotFor(root, "IMG_1234.jpg")
	must(t, os.MkdirAll(slot.DirPath(), 0755))
	must(t, os.WriteFile(filepath.Join(slot.DirPath(), "IMG_1234.jpg"), []byte("v1"), 0644))
	must(t, os.WriteFile(filepath.Join(slot.DirPath(), "IMG_1234-2.jpg"), []byte("v2"), 0644))
	must(t, os.WriteFile(filepath.Join(slot.DirPath(), "IMG_1234-3.jpg"), []byte("v3"), 0644))

	r := NewCollisionResolver()
	res, err := r.AllocateName(slot, incoming)
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalName != "IMG_1234-4.jpg" {
		t.Errorf("final name: got %q want IMG_1234-4.jpg", res.FinalName)
	}
}

func TestCollisionResolver_ParallelSameDir(t *testing.T) {
	// 2 ワーカーが同じディレクトリで同じ名前を奪い合っても、-2 / -3 にきれいに分かれること
	root := t.TempDir()
	slot := slotFor(root, "IMG_1234.jpg")
	must(t, os.MkdirAll(slot.DirPath(), 0755))
	must(t, os.WriteFile(slot.FullPath(), []byte("existing"), 0644))

	incoming1 := filepath.Join(root, "a.jpg")
	incoming2 := filepath.Join(root, "b.jpg")
	must(t, os.WriteFile(incoming1, []byte("worker-a"), 0644))
	must(t, os.WriteFile(incoming2, []byte("worker-b"), 0644))

	r := NewCollisionResolver()
	var wg sync.WaitGroup
	results := make([]Resolution, 2)
	errs := make([]error, 2)
	inputs := []string{incoming1, incoming2}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res, err := r.AllocateName(slot, inputs[idx])
			results[idx] = res
			errs[idx] = err
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d: %v", i, err)
		}
	}
	// 両者の FinalName が異なる
	if results[0].FinalName == results[1].FinalName {
		t.Errorf("both workers got same name: %q", results[0].FinalName)
	}
}
