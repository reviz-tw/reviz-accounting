package models

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	filestore "github.com/hcchien/reviz-accounting/internal/storage"
)

const MaxAcceptanceDocumentBytes = 20 << 20

type AcceptanceDocument struct {
	ID, ProjectID, SourceProjectID, QuoteID, ProjectQuoteID       int64
	QuoteNo, StorageKey, OriginalFilename, ContentType, CreatedAt string
	SizeBytes, UploadedByID                                       int64
}

func NewAcceptanceDocument(filename string, data []byte, userID int64) (*AcceptanceDocument, error) {
	if len(data) > MaxAcceptanceDocumentBytes {
		return nil, fmt.Errorf("回簽文件不可超過 20 MB")
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || http.DetectContentType(data) != "application/pdf" {
		return nil, fmt.Errorf("請上傳 PDF 格式的客戶回簽報價單或合約")
	}
	filename = filepath.Base(strings.ReplaceAll(filename, `\`, "/"))
	if filename == "." || filename == "" {
		return nil, fmt.Errorf("回簽文件名稱不可空白")
	}
	key := make([]byte, 16)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return &AcceptanceDocument{StorageKey: "quote-acceptances/" + hex.EncodeToString(key) + ".pdf", OriginalFilename: filename, ContentType: "application/pdf", SizeBytes: int64(len(data)), UploadedByID: userID}, nil
}

func (a *AcceptanceDocument) Upload(ctx context.Context, store filestore.Store, data []byte) error {
	if store == nil {
		return fmt.Errorf("附件儲存空間尚未設定")
	}
	if err := store.Put(ctx, a.StorageKey, a.ContentType, bytes.NewReader(data)); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = store.Delete(cleanupCtx, a.StorageKey)
		return err
	}
	return nil
}

// Save is part of the acceptance transaction so a project cannot be created without its signed document.
func (a *AcceptanceDocument) Save(tx *sql.Tx) error {
	if a == nil || a.StorageKey == "" || a.SizeBytes <= 0 {
		return fmt.Errorf("請先上傳客戶回簽的報價單或合約")
	}
	return tx.QueryRow(`INSERT INTO quote_acceptance_documents(project_id,source_project_id,quote_id,project_quote_id,quote_no,storage_key,original_filename,content_type,size_bytes,uploaded_by_id)
 VALUES($1,NULLIF($2,0),NULLIF($3,0),NULLIF($4,0),$5,$6,$7,$8,$9,NULLIF($10,0)) RETURNING id`,
		a.ProjectID, a.SourceProjectID, a.QuoteID, a.ProjectQuoteID, a.QuoteNo, a.StorageKey, a.OriginalFilename, a.ContentType, a.SizeBytes, a.UploadedByID).Scan(&a.ID)
}

func ListAcceptanceDocuments(d *sql.DB, projectID int64) ([]AcceptanceDocument, error) {
	rows, err := d.Query(`SELECT id,project_id,quote_no,original_filename,created_at FROM quote_acceptance_documents WHERE project_id=$1 OR source_project_id=$1 ORDER BY id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []AcceptanceDocument
	for rows.Next() {
		var a AcceptanceDocument
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.QuoteNo, &a.OriginalFilename, &a.CreatedAt); err != nil {
			return nil, err
		}
		docs = append(docs, a)
	}
	return docs, rows.Err()
}
