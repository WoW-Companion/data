package fetch

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestTableURL(t *testing.T) {
	if got, want := TableURL("https://x.test", "Item", "1.2.3.4"), "https://x.test/db2/Item/csv?version=1.2.3.4"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestMakeProvenance(t *testing.T) {
	p := MakeProvenance("1.2.3.4", "2026-11-20T00:00:00Z", []string{"B", "A"})
	if !reflect.DeepEqual(p.Tables, []string{"A", "B"}) || p.Source != "wago.tools" || p.Build != "1.2.3.4" || p.Credit == "" || p.License == "" {
		t.Fatalf("%+v", p)
	}
}

const buildsJSON = `{"wow":[{"version":"12.0.0.1","created_at":"2026-12-05 00:00:00"}],
"wowf":[{"version":"1.60.1.71139","created_at":"2026-11-25 19:13:07"},{"version":"1.60.1.71309","created_at":"2026-12-05 00:57:08"},{"version":"1.60.1.71091","created_at":"2026-11-24 15:21:07"}]}`

func TestParseBuildsAndOlderBuilds(t *testing.T) {
	got, err := ParseBuilds([]byte(buildsJSON), "wowf")
	if want := []string{"1.60.1.71309", "1.60.1.71139", "1.60.1.71091"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := ParseBuilds([]byte(buildsJSON), "nope"); err == nil {
		t.Error("an unknown product was accepted")
	}
	if got, want := OlderBuilds(got, "1.60.1.71309"), []string{"1.60.1.71139", "1.60.1.71091"}; !reflect.DeepEqual(got, want) {
		t.Errorf("older than the newest: %v", got)
	}
	if got := OlderBuilds([]string{"1.60.1.71139", "1.60.1.71091"}, "1.60.1.71309"); len(got) != 2 {
		t.Errorf("an unlisted build derives from the newest listed ones: %v", got)
	}
}

// serve answers the table CSVs of the builds in ok and HTTP 400 for any other build, as
// wago.tools does for a build it does not hold.
func serve(ok ...string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/builds" {
			w.Write([]byte(buildsJSON))
			return
		}
		if slices.Contains(ok, r.URL.Query().Get("version")) {
			w.Write([]byte("ID\n1\n"))
			return
		}
		http.Error(w, "bad version", http.StatusBadRequest)
	}))
}

func TestResolveDerivesFromNewestServedBuild(t *testing.T) {
	Delay = 0
	srv := serve("1.60.1.71139")
	defer srv.Close()
	cache := t.TempDir()
	prov, src, err := Resolve(srv.URL, "1.60.1.71309", cache, []string{"Map"})
	if err != nil || src != "1.60.1.71139" || prov.Build != "1.60.1.71139" {
		t.Fatalf("%+v %q %v", prov, src, err)
	}
	if got, err := ReadDerived(cache, "1.60.1.71309"); err != nil || got != "1.60.1.71139" {
		t.Fatalf("marker %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(cache, "1.60.1.71139", "Map.csv")); err != nil {
		t.Error(err)
	}
}

func TestResolveUsesOwnTablesAndClearsTheMarker(t *testing.T) {
	Delay = 0
	srv := serve("1.60.1.71309", "1.60.1.71139")
	defer srv.Close()
	cache := t.TempDir()
	os.MkdirAll(filepath.Join(cache, "1.60.1.71309"), 0o755)
	os.WriteFile(filepath.Join(cache, "1.60.1.71309", DerivedFile), []byte(`{"source_build":"1.60.1.71139"}`), 0o644)
	_, src, err := Resolve(srv.URL, "1.60.1.71309", cache, []string{"Map"})
	if err != nil || src != "" {
		t.Fatalf("%q %v", src, err)
	}
	if got, _ := ReadDerived(cache, "1.60.1.71309"); got != "" {
		t.Errorf("a stale derived marker survived: %q", got)
	}
}

func TestResolveKeepsServerFailuresFailures(t *testing.T) {
	Delay = 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusForbidden) }))
	defer srv.Close()
	if _, _, err := Resolve(srv.URL, "1.60.1.71309", t.TempDir(), []string{"Map"}); err == nil || NotServed(err) {
		t.Fatalf("a 403 must stay a failure, got %v", err)
	}
}
