# Ownship CLI

`ownship` is the command-line client for [Ownship](https://ownship.dev): deploy from your terminal,
stream build and runtime logs, manage env vars, machines, databases and your team, or open the
full-screen terminal UI. It drives everything the dashboard can do.

This repository is a read-only mirror of the CLI's source, one commit per release, published so you
can audit what you install. Issues and pull requests are not monitored here.

## Install

The install guide, for macOS, Linux and Windows, is at
**<https://docs.ownship.dev/tools/cli>**.

On macOS and Linux:

```sh
curl -fsSL https://assets.ownship.dev/install-cli.sh | sh
```

The script picks the build for your platform, verifies its checksum and installs it to
`/usr/local/bin` (or `~/.local/bin` without root). On Windows, use the
[installer](https://assets.ownship.dev/cli/releases/latest/cli-windows-installer.exe) or, for managed
machines, the [MSI](https://assets.ownship.dev/cli/releases/latest/cli-windows-amd64.msi).

## Get started

```sh
ownship login            # authorize in the browser (or --token in CI)
ownship link my-api      # bind this directory to a project
ownship deploy           # deploy and stream the build logs
ownship logs --runtime   # tail the running app
ownship help             # every command
```

## Updates

`ownship update` installs the latest release over the binary you run. It only accepts a release
whose checksums are signed with Ownship's ed25519 release key, the one in
`internal/updater/updater.go`, and never a version older than yours.

## Verify a release

Release public key: `5uvfn0cZ7/bKfnJ/nRBNox1/fQ7LlPr9B7nS0oq3QZQ=`

```sh
curl -fsSLO https://assets.ownship.dev/cli/releases/latest/checksums.txt
curl -fsSLO https://assets.ownship.dev/cli/releases/latest/checksums.txt.sig
node -e '
const c = require("crypto"), fs = require("fs");
const key = c.createPublicKey({ format: "jwk", key: { kty: "OKP", crv: "Ed25519",
  x: Buffer.from("5uvfn0cZ7/bKfnJ/nRBNox1/fQ7LlPr9B7nS0oq3QZQ=", "base64").toString("base64url") } });
const sig = Buffer.from(fs.readFileSync("checksums.txt.sig", "utf8").trim(), "base64");
console.log(c.verify(null, fs.readFileSync("checksums.txt"), key, sig) ? "signature OK" : "MISMATCH");'
sha256sum --check --ignore-missing checksums.txt
```

Replace `latest` with a version, such as `2.0.1`, to check a specific release.

## Build from source

Requires Go 1.26.

```sh
make build       # ./ownship for this machine
make build-all   # dist/cli-{darwin,linux,windows}-{amd64,arm64} + checksums.txt
make test
```

## License

All rights reserved. The source is published for audit only; see [LICENSE](LICENSE).
