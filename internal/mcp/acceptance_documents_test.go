package mcp

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/hcchien/reviz-accounting/internal/auth"
)

func TestMCPAcceptanceRequiresSignedPDF(t *testing.T) {
	s := &Server{}
	u := &auth.User{ID: 1, Role: auth.RoleOwner}
	for _, a := range []map[string]any{
		{},
		{"signed_document_filename": "signed.pdf", "signed_document_base64": "invalid base64"},
		{"signed_document_filename": "signed.pdf", "signed_document_base64": base64.StdEncoding.EncodeToString([]byte("not PDF"))},
	} {
		if _, _, err := s.uploadAcceptanceDocument(u, a); err == nil {
			t.Fatal("accepted missing or invalid PDF")
		}
	}
	// Validation must happen before database writes even for the legacy project flow.
	if _, err := s.projectManagementWriteForUser(u, "accept_project_quote", map[string]any{}); err == nil || !strings.Contains(err.Error(), "signed_document") {
		t.Fatalf("accept without file = %v", err)
	}
}
