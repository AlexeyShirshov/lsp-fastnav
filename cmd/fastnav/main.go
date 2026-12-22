package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/AlexeyShirshov/lsp-fastnav/internal/symbolserver"
)

func main() {
	cacheDir, err := os.UserCacheDir()
	if err == nil {
		cacheDir = filepath.Join(cacheDir, "lsp-fastnav")
	} else {
		cacheDir = ""
	}
	if err := symbolserver.Serve(os.Stdin, os.Stdout, cacheDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
