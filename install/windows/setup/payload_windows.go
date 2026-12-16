//go:build windows && !uninstaller

package main

import _ "embed"

// Gzipped by the Makefile from dist/; see `make installers`.
var (
	//go:embed payload/ownship-amd64.exe.gz
	cliAMD64 []byte
	//go:embed payload/ownship-arm64.exe.gz
	cliARM64 []byte
	//go:embed payload/uninstall.exe.gz
	uninstaller []byte
)

const isUninstaller = false
