package handlers

import (
	"database/sql"
	"github.com/hcchien/reviz-accounting/internal/models"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestParseHours(t *testing.T) {
	for input, want := range map[string]int{"": 0, "1": 60, "1.5": 90, "0.25": 15} {
		got, err := parseHours(input)
		if err != nil || got != want {
			t.Fatalf("parseHours(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	if _, err := parseHours("-1"); err == nil {
		t.Fatal("negative hours should fail")
	}
}

func TestProjectQuotePrintHasCustomerSignature(t *testing.T) {
	s, err := NewServer(nil, os.DirFS("../.."), nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.renderStandalone(rec, "project_quote_print.html", map[string]any{
		"CompanyName": "睿藝有限公司 ReViz", "FiscalYear": "2026",
		"Quote": models.ProjectQuote{QuoteNo: "Q-1", IssuerName: "睿藝有限公司 ReViz", Currency: "TWD"},
	})
	for _, want := range []string{"客戶簽章", "簽署日期", "break-inside: avoid"} {
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("print missing %q: %s", want, rec.Body.String())
		}
	}
}

func TestQuoteIssuerDefaultIndependentOfBookName(t *testing.T) {
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT); INSERT INTO settings VALUES('company_name','Reviz 帳簿')`); err != nil {
		t.Fatal(err)
	}
	if got := companyQuoteDefaults(&Server{DB: d}).Name; got != "睿藝有限公司 ReViz" {
		t.Fatalf("issuer default = %q", got)
	}
}
