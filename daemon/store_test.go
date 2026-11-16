package main

import (
	"path/filepath"
	"testing"
)

// Deleting a card hides it everywhere but keeps the card and its runs in the database.
func TestDeleteCardKeepsRow(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "ns.db"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.CreateCard(Card{ProjectID: "p_1", Title: "keep me"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.saveRun(Run{ID: "r_1", CardID: c.ID}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteCard(c.ID); err != nil {
		t.Fatal(err)
	}

	if cards, _ := store.Cards(); len(cards) != 0 {
		t.Fatalf("deleted card still listed: %v", cards)
	}
	if _, err := store.Card(c.ID); err != ErrNotFound {
		t.Fatalf("Card(deleted) = %v, want ErrNotFound", err)
	}
	var row Card
	if err := store.get("cards", c.ID, &row); err != nil || row.DeletedAt == "" || row.Title != "keep me" {
		t.Fatalf("row not kept: %+v, %v", row, err)
	}
	if runs, _ := store.Runs(c.ID); len(runs) != 1 {
		t.Fatalf("runs not kept: %v", runs)
	}
}
