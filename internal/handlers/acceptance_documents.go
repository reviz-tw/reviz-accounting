package handlers

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/hcchien/reviz-accounting/internal/auth"
	"github.com/hcchien/reviz-accounting/internal/models"
)

func (s *Server) readAcceptanceDocument(w http.ResponseWriter, r *http.Request) (*models.AcceptanceDocument, []byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, models.MaxAcceptanceDocumentBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		return nil, nil, fmt.Errorf("請上傳客戶回簽的報價單或合約（PDF，最多 20 MB）")
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["signed_document"]
	if len(files) != 1 {
		return nil, nil, fmt.Errorf("請上傳一份客戶回簽的報價單或合約")
	}
	file, err := files[0].Open()
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, models.MaxAcceptanceDocumentBytes+1))
	if err != nil {
		return nil, nil, err
	}
	var userID int64
	if u := auth.FromContext(r.Context()); u != nil {
		userID = u.ID
	}
	doc, err := models.NewAcceptanceDocument(files[0].Filename, data, userID)
	return doc, data, err
}

func (s *Server) cleanupAcceptanceDocument(doc *models.AcceptanceDocument) {
	// Cleanup must still run when the uploading request has been cancelled.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = s.Attachments.Delete(ctx, doc.StorageKey)
}

func (s *Server) acceptanceDocumentDownload(w http.ResponseWriter, r *http.Request) {
	var a models.AcceptanceDocument
	err := s.DB.QueryRow(`SELECT storage_key,original_filename,content_type,size_bytes FROM quote_acceptance_documents WHERE id=$1 AND (project_id=$2 OR source_project_id=$2)`, parseInt64(r.PathValue("documentID")), parseInt64(r.PathValue("id"))).Scan(&a.StorageKey, &a.OriginalFilename, &a.ContentType, &a.SizeBytes)
	if err != nil {
		http.Error(w, "找不到回簽文件", http.StatusNotFound)
		return
	}
	f, err := s.Attachments.Open(r.Context(), a.StorageKey)
	if err != nil {
		s.error500(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Length", fmt.Sprint(a.SizeBytes))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.OriginalFilename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = io.Copy(w, f)
}
