package webui

import (
	"strings"
	"testing"
)

func TestLibraryFolderCardIsWholeCardClickable(t *testing.T) {
	jsBytes, err := webAssets.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)
	for _, want := range []string{
		`card.classList.add("is-openable")`,
		`card.addEventListener("click", () => openBook(book.name, card))`,
		`card.addEventListener("keydown"`,
		`el(book.kind === "folder" ? "span" : "button", "book-open")`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("folder card is not whole-card clickable; missing %q", want)
		}
	}
	cssBytes, err := webAssets.ReadFile("web/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(cssBytes)
	for _, want := range []string{
		".book-card.is-openable { cursor: pointer; }",
		".book-card.is-openable:focus-visible",
		".book-card.is-opening",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("folder card style missing %q", want)
		}
	}
}
