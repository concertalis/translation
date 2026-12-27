package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	pluralsSize  = 76770
	ordinalsSize = 19570
	likelySize   = 222356
)

var sourceDigests = map[string]string{
	"plurals.json":       "166cc4c4d7f45a3888c781e4e48974aab40f50bd42e592eacdcc79419f280353",
	"ordinals.json":      "3d2b2e70009e0d655f459683d1a32a124b13e75438c7ddc084e6597d3b460e6a",
	"likelySubtags.json": "95447c75a7e54f7f9900f696ca96881aa2f6fab26d3c1f897f5f3c2a21e876fb",
}

func TestEmbeddedSourcesMatchNotice(t *testing.T) {
	wantSizes := map[string]int{
		"plurals.json":       pluralsSize,
		"ordinals.json":      ordinalsSize,
		"likelySubtags.json": likelySize,
	}
	for name, want := range sourceDigests {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) != wantSizes[name] {
			t.Errorf("%s size = %d bytes, want %d", name, len(data), wantSizes[name])
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s SHA-256 = %s, want %s", name, got, want)
		}
		if !bytes.Contains(data, []byte(`"_cldrVersion": "49"`)) {
			t.Errorf("%s does not declare CLDR 49", name)
		}
		if !bytes.Contains(data, []byte(`"_unicodeVersion": "16.0.0"`)) {
			t.Errorf("%s does not declare Unicode 16.0.0", name)
		}
	}
}

func TestGeneratorOutputMatchesCommittedTables(t *testing.T) {
	pluralA, likelyA, err := generate("testdata")
	if err != nil {
		t.Fatal(err)
	}
	pluralB, likelyB, err := generate("testdata")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pluralA, pluralB) || !bytes.Equal(likelyA, likelyB) {
		t.Fatal("generator output is not deterministic")
	}
	if len(pluralA) != 32999 {
		t.Errorf("plural table size = %d bytes, want 32999", len(pluralA))
	}
	if len(likelyA) != 19532 {
		t.Errorf("likely-script table size = %d bytes, want 19532", len(likelyA))
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"plural_tables.go", pluralA},
		{"likely_script.go", likelyA},
	} {
		committed, err := os.ReadFile(filepath.Join("..", "..", tc.name))
		if err != nil {
			t.Fatalf("committed %s: %v", tc.name, err)
		}
		if !bytes.Equal(committed, tc.data) {
			t.Errorf("%s differs from generator output", tc.name)
		}
		text := string(committed)
		for _, want := range []string{
			"// Code generated",
			"CLDR 49.0.0",
			"raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/",
			"package translation",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s header missing %q", tc.name, want)
			}
		}
	}
	pluralText := string(pluralA)
	for _, want := range []string{"plurals.json", "ordinals.json", `const CLDRVersion = "49"`} {
		if !strings.Contains(pluralText, want) {
			t.Errorf("plural_tables.go missing %q", want)
		}
	}
	if !strings.Contains(string(likelyA), "likelySubtags.json") {
		t.Error("likely_script.go header does not name likelySubtags.json")
	}
}
