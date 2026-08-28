// Copyright (c) 2026 PlanetScale Inc. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package localpkg_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// protoRoot is the vendored protobuf tree supplying protoc.
const protoRoot = "_vendor/protobuf-21.12"

// srcDir is the proto root for these fixtures (both files import relative to it).
const srcDir = "testproto/localpkg"

// runProtoc invokes the vendored protoc with the given vtproto opts and the
// supplied .proto inputs, returning the generated outer_vtproto.pb.go bytes.
func runProtoc(t *testing.T, repoRoot, plugin, outDir string, opts []string, protos ...string) string {
	t.Helper()
	args := []string{
		"--proto_path=" + filepath.Join(repoRoot, srcDir),
		"--go-vtproto_out=" + outDir,
		"--plugin=protoc-gen-go-vtproto=" + plugin,
		"--go-vtproto_opt=paths=source_relative",
		"--go-vtproto_opt=features=clone+equal",
	}
	for _, o := range opts {
		args = append(args, "--go-vtproto_opt="+o)
	}
	args = append(args, protos...)

	cmd := exec.Command(filepath.Join(repoRoot, protoRoot, "src", "protoc"), args...)
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("protoc failed: %v\n%s", err, out)
	}
	generated := filepath.Join(outDir, "outer_vtproto.pb.go")
	b, err := os.ReadFile(generated)
	if err != nil {
		t.Fatalf("reading generated outer: %v", err)
	}
	return string(b)
}

// TestLocalPackageFlagDecouplesLocalClassification shows that --local-package
// makes a per-file protoc invocation produce byte-identical gencode to a
// batched invocation, by declaring an imported package local independent of
// file_to_generate.
func TestLocalPackageFlagDecouplesLocalClassification(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping protoc integration test in -short mode")
	}
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repoRoot, protoRoot, "src", "protoc")); err != nil {
		t.Skipf("vendored protoc not found: %v", err)
	}

	// Build the plugin into a temp dir.
	tmp, err := os.MkdirTemp("", "vtproto-localpkg-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	plugin := filepath.Join(tmp, "protoc-gen-go-vtproto")
	build := exec.Command("go", "build", "-o", plugin, "./cmd/protoc-gen-go-vtproto")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building plugin: %v\n%s", err, out)
	}

	// Per-scenario output dirs so generations don't clobber each other.
	batchDir := filepath.Join(tmp, "batch")
	perFileDir := filepath.Join(tmp, "perfile")
	flagDir := filepath.Join(tmp, "flag")
	fileFlagDir := filepath.Join(tmp, "fileflag")
	for _, d := range []string{batchDir, perFileDir, flagDir, fileFlagDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// A: batched invocation generates both packages; inner is local via
	//    file_to_generate, so Outer calls inner.Inner.CloneVT() directly.
	batch := runProtoc(t, repoRoot, plugin, batchDir, nil,
		"outer.proto", "inner/inner.proto")

	// B: per-file invocation generates only outer; inner is imported (not in
	//    file_to_generate), so Outer falls back to the interface{} path.
	perFile := runProtoc(t, repoRoot, plugin, perFileDir, nil, "outer.proto")

	// C: per-file invocation with --local-package declaring inner local.
	withFlag := runProtoc(t, repoRoot, plugin, flagDir,
		[]string{"local-package=localpkg.inner"}, "outer.proto")

	// D: per-file invocation with --local-package-file pointing at a file
	//    listing the same package.
	pkgFile := filepath.Join(tmp, "packages.txt")
	if err := os.WriteFile(pkgFile, []byte("# local packages\nlocalpkg.inner\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withFileFlag := runProtoc(t, repoRoot, plugin, fileFlagDir,
		[]string{"local-package-file=" + pkgFile}, "outer.proto")

	// The flag must reproduce the batched output byte-for-byte.
	if batch != withFlag {
		t.Errorf("batched and --local-package output differ:\n--- batch ---\n%s\n--- flag ---\n%s", batch, withFlag)
	}
	if batch != withFileFlag {
		t.Errorf("batched and --local-package-file output differ:\n--- batch ---\n%s\n--- fileflag ---\n%s", batch, withFileFlag)
	}

	// Without the flag, the per-file output must diverge: it uses the
	// interface{} type-assertion fallback instead of the direct CloneVT call.
	if batch == perFile {
		t.Fatalf("batched and per-file output are identical; local classification did not change gencode:\n%s", batch)
	}
	if !strings.Contains(batch, "m.InnerMsg.CloneVT()") {
		t.Errorf("batched output missing direct CloneVT call:\n%s", batch)
	}
	if !strings.Contains(perFile, "interface{}(rhs).(interface{ CloneVT() *") {
		t.Errorf("per-file output missing interface{} fallback:\n%s", perFile)
	}
	if strings.Contains(withFlag, "interface{}(rhs).(interface{ CloneVT() *") {
		t.Errorf("--local-package output still uses fallback path:\n%s", withFlag)
	}
}
