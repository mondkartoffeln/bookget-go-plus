package webui

import (
	"strings"
	"testing"
)

func TestLibraryCardsAreWholeCardClickable(t *testing.T) {
	jsBytes, err := webAssets.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)
	for _, want := range []string{
		`card.classList.add("is-openable")`,
		`card.addEventListener("click", () => openBook(book.name, card))`,
		`card.addEventListener("keydown"`,
		"card.setAttribute(\"aria-label\", `${book.kind === \"folder\" ? \"打开文件夹\" : \"打开文件\"} ${book.name}`)",
		`const open = el("span", "book-open")`,
		`book.kind === "folder" ? "单击打开文件夹" : "用默认应用打开"`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("library card is not whole-card clickable for files and folders; missing %q", want)
		}
	}
	for _, old := range []string{
		`el(book.kind === "folder" ? "span" : "button", "book-open")`,
		`在目录中显示`,
	} {
		if strings.Contains(js, old) {
			t.Fatalf("old folder-only click/reveal behavior remains: %q", old)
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
			t.Fatalf("library card style missing %q", want)
		}
	}
}

func TestLibraryCardsUseTypedIcons(t *testing.T) {
	jsBytes, err := webAssets.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)
	for _, want := range []string{
		`const IMAGE_FILE_EXTS = new Set(["jpg", "jpeg", "png", "gif", "tif", "tiff", "webp"]);`,
		`if (book.kind === "folder") return "folder";`,
		`if (ext === "pdf") return "pdf";`,
		`if (IMAGE_FILE_EXTS.has(ext)) return "image";`,
		`return "file";`,
		`function setLibraryGlyph(parent, kind)`,
		`label.textContent = "PDF";`,
		`setLibraryGlyph(glyph, glyphKind)`,
		`cover.appendChild(el("span", "book-type", libraryGlyphLabel(glyphKind)));`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("library card typed icons missing %q", want)
		}
	}
	cssBytes, err := webAssets.ReadFile("web/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(cssBytes)
	for _, want := range []string{
		".book-glyph { display: flex; align-items: flex-end; }",
		".library-glyph { width: 46px; height: 46px;",
		".library-glyph text { fill: currentColor; stroke: none;",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("library card typed-icon style missing %q", want)
		}
	}
}
