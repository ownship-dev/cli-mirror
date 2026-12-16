//go:build windows && uninstaller

package main

// The uninstaller is this program without the payload, copied beside ownship.exe.
var cliAMD64, cliARM64, uninstaller []byte

const isUninstaller = true
