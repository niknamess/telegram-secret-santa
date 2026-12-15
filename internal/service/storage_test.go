package service

import (
	"testing"
)

func TestClearAllPreservesForeignRedisKeys(t *testing.T) {
	storage, server := newTestStorage(t)
	if err := storage.SaveParticipant(testParticipants(1)[1]); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveKnownUser(testParticipants(1)[1]); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveRestriction(1, 2, 1); err != nil {
		t.Fatal(err)
	}
	if err := storage.ReplaceAssignments(map[int64]int64{1: 2}); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveDelivery(1); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveGameState(true, true); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveWish(1, "wish"); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveTriggerMessage("trigger", "response"); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveComment(2, 1, "comment"); err != nil {
		t.Fatal(err)
	}
	server.Set("foreign:key", "must survive")

	if err := storage.ClearAll(); err != nil {
		t.Fatal(err)
	}
	value, err := server.Get("foreign:key")
	if err != nil || value != "must survive" {
		t.Fatalf("foreign key was removed: value=%q err=%v", value, err)
	}
	keys := server.Keys()
	if len(keys) != 1 || keys[0] != "foreign:key" {
		t.Fatalf("unexpected keys after reset: %v", keys)
	}
}

func TestReplaceAssignmentsRemovesStaleAssignmentsAndDeliveries(t *testing.T) {
	storage, _ := newTestStorage(t)
	if err := storage.SaveAssignment(99, 100); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveDelivery(99); err != nil {
		t.Fatal(err)
	}
	if err := storage.SaveDelivery(1); err != nil {
		t.Fatal(err)
	}

	replacement := map[int64]int64{1: 2, 2: 1}
	if err := storage.ReplaceAssignments(replacement); err != nil {
		t.Fatal(err)
	}
	assignments, err := storage.GetAllAssignments()
	if err != nil {
		t.Fatal(err)
	}
	if len(assignments) != len(replacement) {
		t.Fatalf("unexpected assignments: %v", assignments)
	}
	for giverID, receiverID := range replacement {
		if assignments[giverID] != receiverID {
			t.Fatalf("assignment for %d: got %d, want %d", giverID, assignments[giverID], receiverID)
		}
	}
	deliveries, err := storage.GetAllDeliveries()
	if err != nil {
		t.Fatal(err)
	}
	if len(deliveries) != 0 {
		t.Fatalf("stale delivery markers remain: %v", deliveries)
	}
	active, started, err := storage.GetGameState()
	if err != nil {
		t.Fatal(err)
	}
	if !active || started {
		t.Fatalf("replacement did not atomically reset game state: active=%t started=%t", active, started)
	}
}

func TestStorageReturnsCorruptedDataErrors(t *testing.T) {
	storage, server := newTestStorage(t)
	server.Set("participant:1", "{not-json")
	if _, err := storage.GetAllParticipants(); err == nil {
		t.Fatal("corrupted participant JSON was silently ignored")
	}

	server.Set("assignment:1", "not-an-integer")
	if _, err := storage.GetAllAssignments(); err == nil {
		t.Fatal("corrupted assignment was silently ignored")
	}
}
