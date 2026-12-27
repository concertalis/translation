package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	sources := flag.String("sources", filepath.Join("internal", "cldrgen", "testdata"), "directory containing the pinned CLDR JSON files")
	outDir := flag.String("out", ".", "directory that receives plural_tables.go and likely_script.go")
	flag.Parse()

	pluralSrc, likelySrc, err := generate(*sources)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cldrgen:", err)
		os.Exit(1)
	}
	for name, data := range map[string][]byte{
		"plural_tables.go": pluralSrc,
		"likely_script.go": likelySrc,
	} {
		if err := os.WriteFile(filepath.Join(*outDir, name), data, 0o644); err != nil { //nolint:gosec // generated source files use ordinary read permissions
			fmt.Fprintln(os.Stderr, "cldrgen:", err)
			os.Exit(1)
		}
	}
	fmt.Println("cldrgen: wrote plural_tables.go and likely_script.go")
}
