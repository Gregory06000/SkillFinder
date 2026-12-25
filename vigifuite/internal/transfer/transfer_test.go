package transfer

import (
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"vigifuite/internal/model"
)

var list = []model.Service{
	{ID: "secret-interne", Name: "Netflix", Domain: "netflix.com", Email: "alice@exemple.fr"},
	{Name: `=HYPERLINK("http://pirate.example")`, Domain: "exemple.fr", Links: model.Links{Password: "https://exemple.fr/mdp"}},
}

func TestExportJSON(t *testing.T) {
	raw, err := JSON(list, false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if s := string(raw); strings.Contains(s, "alice") || strings.Contains(s, "secret-interne") {
		t.Fatalf("les adresses ne sont exportées que sur demande :\n%s", s)
	}
	raw, _ = JSON(list, true, time.Now())
	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Format != "vigifuite" || doc.Services[0].Email != "alice@exemple.fr" || doc.Services[1].Links.Password == "" {
		t.Fatalf("%+v, %v", doc, err)
	}
	if raw, _ := JSON(nil, true, time.Now()); !strings.Contains(string(raw), `"services": []`) {
		t.Fatalf("une liste vide reste un document valide :\n%s", raw)
	}
}

func TestExportCSV(t *testing.T) {
	raw, err := CSV(list, true)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(raw), "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 3 || rows[1][2] != "alice@exemple.fr" {
		t.Fatalf("%v, %v", rows, err)
	}
	if !strings.HasPrefix(rows[2][0], "'=") {
		t.Fatalf("une formule doit être neutralisée : %q", rows[2][0])
	}
	if raw, _ := CSV(list, false); strings.Contains(string(raw), "alice") {
		t.Fatal("les adresses ne sont exportées que sur demande")
	}
}
