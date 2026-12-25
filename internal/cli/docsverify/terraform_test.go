// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package docsverify

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTerraformAddressTruthHCLAndJSON(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	hclContent := `# Leading comment
// Another comment
/* Block
   comment with resource "aws_s3_bucket" "fake" {} */
resource "aws_s3_bucket" "logs" {
  bucket = "example-${var.env}"
  policy = <<-EOF
    resource "aws_s3_bucket" "in_heredoc" {}
  EOF
}

data "aws_iam_policy_document" "reader" {
  statement {
    actions = ["s3:GetObject"]
  }
}

module "network" {
  source = "./modules/network"
}
`
	if err := os.WriteFile(filepath.Join(root, "main.tf"), []byte(hclContent), 0o600); err != nil {
		t.Fatalf("write main.tf: %v", err)
	}
	jsonContent := `{
  "resource": [
    {"aws_dynamodb_table": {"locks": {"name": "locks"}}}
  ],
  "data": {
    "aws_caller_identity": {"current": {}}
  },
  "module": {
    "dns": {"source": "./modules/dns"}
  }
}`
	if err := os.WriteFile(filepath.Join(root, "extra.tf.json"), []byte(jsonContent), 0o600); err != nil {
		t.Fatalf("write extra.tf.json: %v", err)
	}
	// .terraform directory must be skipped.
	if err := os.MkdirAll(filepath.Join(root, ".terraform"), 0o700); err != nil {
		t.Fatalf("mkdir .terraform: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".terraform", "downloaded.tf"), []byte(`resource "aws_s3_bucket" "ignored" {}`), 0o600); err != nil {
		t.Fatalf("write downloaded.tf: %v", err)
	}

	addresses, complete := terraformAddressTruth(root)
	if !complete {
		t.Fatal("terraformAddressTruth complete = false, want true")
	}
	for _, want := range []string{
		"aws_s3_bucket.logs",
		"data.aws_iam_policy_document.reader",
		"module.network",
		"aws_dynamodb_table.locks",
		"data.aws_caller_identity.current",
		"module.dns",
	} {
		if _, ok := addresses[want]; !ok {
			t.Fatalf("missing address %q in %v", want, addresses)
		}
	}
	for _, unwanted := range []string{
		"aws_s3_bucket.fake",
		"aws_s3_bucket.in_heredoc",
		"aws_s3_bucket.ignored",
	} {
		if _, ok := addresses[unwanted]; ok {
			t.Fatalf("unexpected address %q parsed", unwanted)
		}
	}
}

func TestTerraformAddressTruthMarksInvalidFilesIncomplete(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		file    string
		content string
	}{
		{"unclosed brace", "main.tf", `resource "aws_s3_bucket" "logs" {`},
		{"extra close brace", "main.tf", `resource "aws_s3_bucket" "logs" {}}`},
		{"unclosed string", "main.tf", `resource "aws_s3_bucket" "logs`},
		{"unclosed block comment", "main.tf", `/* never closed`},
		{"unclosed heredoc", "main.tf", "resource \"aws_s3_bucket\" \"logs\" {\n  x = <<EOF\nhello\n}\n"},
		{"invalid tf.json", "main.tf.json", `{not valid json`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, tc.file), []byte(tc.content), 0o600); err != nil {
				t.Fatalf("write %s: %v", tc.file, err)
			}
			_, complete := terraformAddressTruth(root)
			if complete {
				t.Fatalf("%s: terraformAddressTruth complete = true, want false", tc.name)
			}
			resolver := NewTerraformAddressResolver(root)
			res := resolver(DocumentInput{Path: "README.md"}, "terraform/aws_s3_bucket.absent")
			if res.Supported {
				t.Fatalf("%s: incomplete scan should return unsupported, got %+v", tc.name, res)
			}
		})
	}
}

func TestTerraformAddressTruthAllmanBraceHeaders(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	hclContent := `top_attr = "ignored"
resource "aws_s3_bucket" "allman_logs"
{
  bucket = "example"
}

data "aws_iam_policy_document" "allman_reader"
{
}

module "allman_network"
{
  source = "./modules/network"
}
`
	if err := os.WriteFile(filepath.Join(root, "allman.tf"), []byte(hclContent), 0o600); err != nil {
		t.Fatalf("write allman.tf: %v", err)
	}
	addresses, complete := terraformAddressTruth(root)
	if !complete {
		t.Fatal("terraformAddressTruth complete = false, want true")
	}
	for _, want := range []string{
		"aws_s3_bucket.allman_logs",
		"data.aws_iam_policy_document.allman_reader",
		"module.allman_network",
	} {
		if _, ok := addresses[want]; !ok {
			t.Fatalf("missing Allman-brace address %q in %v", want, addresses)
		}
	}
}
