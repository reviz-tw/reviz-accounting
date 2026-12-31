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

func TestProjectIncomeProgress(t *testing.T) {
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
			(3,'未設定',NULL,NULL,'','not_started'),(4,'未收',NULL,NULL,'','in_progress'),
			(5,'超收',NULL,NULL,'','in_progress'),(6,'零預算',NULL,NULL,'','in_progress');
		CREATE TABLE project_budgets(project_id INTEGER, total_amount_cents INTEGER);
		INSERT INTO project_budgets VALUES (1,400000),(2,200000),(4,50000),(5,100000),(6,0);
		CREATE TABLE transactions(project_id INTEGER, amount_cents INTEGER, to_account_id INTEGER, from_account_id INTEGER);
		INSERT INTO transactions VALUES
			(1,60000,1,NULL),(1,40000,2,NULL),(1,5000,NULL,1),(1,7500,2,1),
			(2,200000,1,NULL),(3,12300,1,NULL),(5,125000,1,NULL),(NULL,90000,1,NULL);`)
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
		`aria-label="部分收入進度" value="100000" max="400000"`, ">25%</strong>",
		"已收專案收入 <b>1,000.00</b>", "專案總預算 <b>4,000.00</b>",
		`aria-label="收清收入進度" value="200000" max="200000"`, ">100%</strong>",
		`aria-label="未收收入進度" value="0" max="50000"`, ">0%</strong>", "尚未設定總預算",
		"已收專案收入 <b>123.00</b>",
		`aria-label="超收收入進度" value="100000" max="100000"`, ">125%</strong>", "已收專案收入 <b>1,250.00</b>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("projects response (%d) missing %q", rec.Code, want)
		}
	}
	if strings.Count(body, "<progress ") != 4 {
		t.Error("expected progress bars only for projects with positive budgets")
	}
}
