package app

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExtractNlcTitle(t *testing.T) {
	cases := []struct {
		name string
		html string
		want string
	}{
		{"hidden input", `<input id="title" name="title" type="hidden" value="墨子"/>`, "墨子"},
		{"attribute order", `<input value='  史  记 ' name='title' type='hidden'>`, "史 记"},
		{"entities", `<input id="title" value="墨子 &amp; 鲁班">`, "墨子 & 鲁班"},
		{"reader script", `<script>var id = parseInt('120287.0'); var title = '墨子'; var identifier='411999013732';</script>`, "墨子"},
		{"title div fallback", `<div class="title"> 墨 子 </div>`, "墨 子"},
	}
	for _, tc := range cases {
		if got := extractNlcTitle([]byte(tc.html)); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestExtractNlcVolumeLinks(t *testing.T) {
	html := `<div id="multiple">
<a class="a1" href="/OutOpenBook/OpenObjectBook?aid=892&bid=120287.0">在线阅读</a>
<a class="a1" href="/OutOpenBook/OpenObjectBook?aid=892&bid=120340.0">在线阅读</a>
</div><div id="catalogDiv">x</div>`
	base, _ := url.Parse("http://read.nlc.cn/allSearch/searchDetail?fid=411999013732")
	got := extractNlcOpenBookURLs(html, base)
	want := []string{
		"http://read.nlc.cn/OutOpenBook/OpenObjectBook?aid=892&bid=120287.0",
		"http://read.nlc.cn/OutOpenBook/OpenObjectBook?aid=892&bid=120340.0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("volume URLs = %#v, want %#v", got, want)
	}
}

func TestNlcVolumeBase(t *testing.T) {
	if got := nlcVolumeBase("墨子", 1); got != "墨子.卷001" {
		t.Fatalf("got %q", got)
	}
	if got := nlcVolumeBase("墨子", 12); got != "墨子.卷012" {
		t.Fatalf("got %q", got)
	}
}

func TestMigrateLegacyNlcFolder(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "411999013732")
	newDir := filepath.Join(root, "墨子")
	if err := os.MkdirAll(oldDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newDir, 0755); err != nil { // ResolveFolder just created it.
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		data := []byte("volume-" + string(rune('0'+i)))
		if err := os.WriteFile(filepath.Join(oldDir, "411999013732_"+pad4(i)+".pdf"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateLegacyNlcFolder(root, "411999013732", "墨子", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("old numeric folder still exists: %v", err)
	}
	for i := 1; i <= 3; i++ {
		p := filepath.Join(newDir, "墨子.卷"+pad3(i)+".pdf")
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("new filename missing: %v", err)
		}
		if string(data) != "volume-"+string(rune('0'+i)) {
			t.Fatalf("content moved incorrectly for %s: %q", p, data)
		}
	}
}

func TestMigrationDoesNotOverwritePopulatedTitleFolder(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "411999013732")
	newDir := filepath.Join(root, "墨子")
	_ = os.MkdirAll(oldDir, 0755)
	_ = os.MkdirAll(newDir, 0755)
	_ = os.WriteFile(filepath.Join(oldDir, "411999013732_0001.pdf"), []byte("old"), 0644)
	_ = os.WriteFile(filepath.Join(newDir, "墨子.卷001.pdf"), []byte("existing"), 0644)
	if err := migrateLegacyNlcFolder(root, "411999013732", "墨子", 1); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(newDir, "墨子.卷001.pdf"))
	if string(got) != "existing" {
		t.Fatalf("existing title folder was overwritten: %q", got)
	}
	if _, err := os.Stat(filepath.Join(oldDir, "411999013732_0001.pdf")); err != nil {
		t.Fatalf("old folder should remain when title folder is in use: %v", err)
	}
}

func pad3(i int) string {
	return fmt.Sprintf("%03d", i)
}

func pad4(i int) string {
	return fmt.Sprintf("%04d", i)
}
