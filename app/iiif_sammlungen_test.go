package app

import (
	"bookget/config"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestIIIFSammlungenUsesManifestOriginalURL(t *testing.T) {
	oldDzi := config.Conf.UseDzi
	config.Conf.UseDzi = true
	defer func() { config.Conf.UseDzi = oldDzi }()

	v3, _ := url.Parse("https://api.digitale-sammlungen.de/iiif/presentation/v3/bsb10150970/manifest")
	i3 := &IIIF{dt: &DownloadTask{Url: v3.String(), UrlParsed: v3}}
	if i3.useDzi() {
		t.Fatal("digitale-sammlungen v3 must use original image URLs, not tile dezoomify")
	}
	i3.xmlContent = []byte(`{"items":[{"items":[{"items":[{"body":{"id":"https://api.digitale-sammlungen.de/iiif/image/v3/bsb10150970_00001/full/max/0/default.jpg","type":"Image","service":[{"id":"https://api.digitale-sammlungen.de/iiif/image/v3/bsb10150970_00001","type":"ImageService3"}]}}]}]}]}`)
	got, err := i3.getCanvasesV3("", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://api.digitale-sammlungen.de/iiif/image/v3/bsb10150970_00001/full/max/0/default.jpg"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("v3 canvases = %#v, want [%q]", got, want)
	}

	v2, _ := url.Parse("https://api.digitale-sammlungen.de/iiif/presentation/v2/bsb10150970/manifest")
	i2 := &IIIF{dt: &DownloadTask{Url: v2.String(), UrlParsed: v2}}
	i2.xmlContent = []byte(`{"sequences":[{"canvases":[{"images":[{"resource":{"@id":"https://api.digitale-sammlungen.de/iiif/image/v2/bsb10150970_00001/full/full/0/default.jpg","service":{"@id":"https://api.digitale-sammlungen.de/iiif/image/v2/bsb10150970_00001"}}}]}]}]}`)
	got, err = i2.getCanvases("", nil)
	if err != nil {
		t.Fatal(err)
	}
	want = "https://api.digitale-sammlungen.de/iiif/image/v2/bsb10150970_00001/full/full/0/default.jpg"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("v2 canvases = %#v, want [%q]", got, want)
	}
}

func TestIIIFOtherHostsKeepDziChoice(t *testing.T) {
	oldDzi := config.Conf.UseDzi
	config.Conf.UseDzi = true
	defer func() { config.Conf.UseDzi = oldDzi }()
	u, _ := url.Parse("https://example.test/iiif/manifest")
	i := &IIIF{dt: &DownloadTask{Url: u.String(), UrlParsed: u}}
	if !i.useDzi() {
		t.Fatal("other IIIF hosts should retain the configured dezoomify mode")
	}
	config.Conf.UseDzi = false
	if i.useDzi() {
		t.Fatal("explicit --dzi=false should always disable dezoomify")
	}
}

func TestIIIFPageFailureIsReturned(t *testing.T) {
	oldConf := config.Conf
	defer func() { config.Conf = oldConf }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "missing page", http.StatusNotFound)
	}))
	defer server.Close()
	i := &IIIF{
		ctx: context.Background(),
		dt:  &DownloadTask{SavePath: t.TempDir()},
	}
	err := i.doNormal([]string{server.URL + "/page.jpg"})
	if err == nil || !strings.Contains(err.Error(), "页下载失败") {
		t.Fatalf("a failed page must be returned as an error, got %v", err)
	}
}
