package handlers

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/hcchien/reviz-accounting/internal/auth"
)

func TestProjectCollectionProgress(t *testing.T) {
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	_, err = d.Exec(`
		CREATE TABLE settings(key TEXT, value TEXT);
		CREATE TABLE projects(id INTEGER, name TEXT, start_date TEXT, end_date TEXT, note TEXT, status TEXT);
		INSERT INTO projects VALUES
			(1,'部分',NULL,NULL,'','in_progress'),(2,'收清',NULL,NULL,'','in_progress'),
			(3,'未設定',NULL,NULL,'','not_started'),(4,'未收',NULL,NULL,'','in_progress');
		CREATE TABLE project_receivables(project_id INTEGER, amount_cents INTEGER, received INTEGER);
		INSERT INTO project_receivables VALUES (1,100000,1),(1,300000,0),(2,200000,1),(4,50000,0);`)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewServer(d, os.DirFS("../.."), nil)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/projects", nil)
	req = req.WithContext(auth.WithUser(req.Context(), &auth.User{Username: "owner", Role: auth.RoleOwner}))
	rec := httptest.NewRecorder()
	s.projectsList(rec, req)
	body := rec.Body.String()
	for _, want := range []string{
		`aria-label="部分收款進度" value="100000" max="400000"`, ">25%</strong>",
		"已收 <b>1,000.00</b>", "應收 <b>4,000.00</b>",
		`aria-label="收清收款進度" value="200000" max="200000"`, ">100%</strong>",
		`aria-label="未收收款進度" value="0" max="50000"`, ">0%</strong>", "尚無應收款",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("projects response (%d) missing %q", rec.Code, want)
		}
	}
	if strings.Count(body, "<progress ") != 3 {
		t.Error("expected progress bars only for projects with receivables")
	}
}
