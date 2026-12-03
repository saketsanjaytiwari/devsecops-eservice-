package main

import "testing"

func TestSafeFilename(t *testing.T) {
	valid := []string{"report.pdf", "archive-01.zip"}
	for _, name := range valid {
		if _, err := safeFilename(name); err != nil {
			t.Errorf("expected %q to be accepted: %v", name, err)
		}
	}
	invalid := []string{"", "../secret.txt", `..\secret.txt`, "folder/file.txt"}
	for _, name := range invalid {
		if _, err := safeFilename(name); err == nil {
			t.Errorf("expected %q to be rejected", name)
		}
	}
}

func TestValidUploadID(t *testing.T) {
	if !validUploadID("upload_12345678") {
		t.Fatal("expected valid upload ID")
	}
	if validUploadID("../../etc/passwd") {
		t.Fatal("expected path-like upload ID to be rejected")
	}
}
