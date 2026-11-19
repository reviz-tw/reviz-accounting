package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/hcchien/reviz-accounting/internal/auth"
)

func createAcceptanceTestTable(t *testing.T, d *sql.DB) {
	t.Helper()
	_, err := d.Exec(`CREATE TABLE quote_acceptance_documents (
 id INTEGER PRIMARY KEY AUTOINCREMENT,project_id INTEGER NOT NULL,source_project_id INTEGER,
 quote_id INTEGER UNIQUE,project_quote_id INTEGER UNIQUE,quote_no TEXT NOT NULL,storage_key TEXT NOT NULL UNIQUE,
 original_filename TEXT NOT NULL,content_type TEXT NOT NULL,size_bytes INTEGER NOT NULL,uploaded_by_id INTEGER,
 created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`)
	if err != nil {
		t.Fatal(err)
	}
}

func signedAcceptanceRequest(t *testing.T, path string, fields url.Values, filename, content string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, values := range fields {
		for _, value := range values {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	if filename != "" {
		file, err := writer.CreateFormFile("signed_document", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestAcceptanceDocumentValidation(t *testing.T) {
	for _, tc := range []struct {
		name, filename, content string
		valid                   bool
	}{
		{"missing", "", "", false},
		{"fake PDF", "signed.pdf", "not a PDF", false},
		{"empty PDF", "signed.pdf", "", false},
		{"oversized", "signed.pdf", "%PDF-1.4\n" + strings.Repeat("x", maxAttachmentBytes), false},
		{"valid", "客戶回簽.pdf", "%PDF-1.4\nsigned", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := signedAcceptanceRequest(t, "/quotes/1/accept", nil, tc.filename, tc.content)
			doc, data, err := (&Server{}).readAcceptanceDocument(httptest.NewRecorder(), req)
			if tc.valid {
				if err != nil || doc.OriginalFilename != tc.filename || string(data) != tc.content {
					t.Fatalf("read = %+v, %v", doc, err)
				}
			} else if err == nil {
				t.Fatal("invalid document accepted")
			}
		})
	}
}

func TestAcceptanceDocumentDownloadRequiresProjectAccess(t *testing.T) {
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	createAcceptanceTestTable(t, d)
	_, err = d.Exec(`CREATE TABLE project_permissions(project_id INTEGER,user_id INTEGER,access_level TEXT);
 INSERT INTO project_permissions VALUES(10,2,'read');
 INSERT INTO quote_acceptance_documents(project_id,source_project_id,quote_id,quote_no,storage_key,original_filename,content_type,size_bytes)
 VALUES(10,20,1,'Q-1','signed-key','客戶回簽.pdf','application/pdf',15)`)
	if err != nil {
		t.Fatal(err)
	}
	store := &testAttachmentStore{objects: map[string][]byte{"signed-key": []byte("%PDF-1.4 signed\n")}}
	s := &Server{DB: d, Attachments: store}
	mux := http.NewServeMux()
	s.Routes(mux)
	for _, tc := range []struct {
		path   string
		userID int64
		role   string
		status int
	}{
		{"/projects/10/acceptance-documents/1", 2, auth.RoleViewer, http.StatusOK},
		{"/projects/10/acceptance-documents/1", 3, auth.RoleViewer, http.StatusForbidden},
		{"/projects/99/acceptance-documents/1", 1, auth.RoleOwner, http.StatusNotFound},
		{"/projects/20/acceptance-documents/1", 1, auth.RoleOwner, http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req = req.WithContext(auth.WithUser(context.Background(), &auth.User{ID: tc.userID, Role: tc.role}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("%s user %d = %d, %s", tc.path, tc.userID, rec.Code, rec.Body.String())
		}
		if rec.Code == http.StatusOK && (rec.Body.String() != "%PDF-1.4 signed\n" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;")) {
			t.Fatal("download contents or filename missing")
		}
	}
}

type failingAcceptanceStore struct{ testAttachmentStore }

func (s *failingAcceptanceStore) Put(context.Context, string, string, io.Reader) error {
	return errors.New("storage unavailable")
}
