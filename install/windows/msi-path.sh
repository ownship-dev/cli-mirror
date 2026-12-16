#!/bin/sh
# Adds the system PATH entry that wixl can't express: the rows WiX writes for
# <Environment Name="PATH" Value="[INSTALLDIR]" Part="last" System="yes" Permanent="no" Action="set"/>.
set -eu
msi=$1
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# "=-*" sets it on install, removes it on uninstall and targets the machine; "[~];" appends.
printf 'Environment\tName\tValue\tComponent_\ns72\tl255\tL255\ts72\nEnvironment\tEnvironment\nPATH\t=-*PATH\t[~];[INSTALLDIR]\tPath\n' > "$tmp/Environment.idt"
msibuild "$msi" -i "$tmp/Environment.idt"
msibuild "$msi" \
  -q "INSERT INTO InstallExecuteSequence (Action, Sequence) VALUES ('RemoveEnvironmentStrings', 3300)" \
  -q "INSERT INTO InstallExecuteSequence (Action, Sequence) VALUES ('WriteEnvironmentStrings', 5200)"
