# lsp-fastnav

[![CI](https://github.com/AlexeyShirshov/lsp-fastnav/actions/workflows/ci.yml/badge.svg)](https://github.com/AlexeyShirshov/lsp-fastnav/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/AlexeyShirshov/lsp-fastnav)](https://github.com/AlexeyShirshov/lsp-fastnav/releases)
[![License](https://img.shields.io/github/license/AlexeyShirshov/lsp-fastnav)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/AlexeyShirshov/lsp-fastnav)](go.mod)

Standalone C# LSP server: workspace symbols, references, and implementations — a fast companion to Roslyn for any LSP client over stdio.
No .NET SDK needed; requires `rg` (ripgrep) on `PATH`. Put `fastnav` on `PATH` or use its absolute path in `command`.

## Install

(a) Download a binary for your OS/arch from [GitHub Releases](https://github.com/AlexeyShirshov/lsp-fastnav/releases) and verify it against `checksums.txt` from the same release (`sha256sum -c checksums.txt`).

(b) Or install it with Go:

```sh
go install github.com/AlexeyShirshov/lsp-fastnav/cmd/fastnav@latest
```

(c) Or build from a clone:

```sh
git clone https://github.com/AlexeyShirshov/lsp-fastnav.git
go build -o fastnav ./cmd/fastnav
```

`fastnav` must be on `PATH` (or use its absolute path in your editor's server `command`).
Requires `rg` (ripgrep) on `PATH`.

Check the installed version with `fastnav --version`.

## Editor setup

### ttt

Merge into ttt settings (see [`examples/ttt-settings.json`](examples/ttt-settings.json)): Roslyn `"order": 0`, `fastnav` `"order": 1`.

```json
{
  "lsp": {
    "servers": {
      "roslyn": {
        "command": ["roslyn-language-server", "--stdio"],
        "languages": {".cs": "csharp"},
        "order": 0
      },
      "fastnav": {
        "command": ["fastnav"],
        "languages": {".cs": "csharp"},
        "order": 1
      }
    }
  }
}
```

### Any LSP client over stdio

`fastnav` speaks LSP over stdio, so any LSP client can run it as a server named `fastnav` for C# files.

Neovim:

```lua
vim.lsp.start({
  name = 'fastnav',
  cmd = { 'fastnav' },
  root_dir = vim.fs.root(0, { '*.sln', '*.csproj', '.git' }),
  filetypes = { 'cs' },
})
```

Helix (`languages.toml`):

```toml
[[language]]
name = "csharp"
language-servers = ["fastnav"]

[language-server.fastnav]
command = "fastnav"
```

## Capabilities

- `workspace/symbol`: open-buffer overlay — unsaved `didOpen`/`didChange` text replaces disk until `didClose`; closed files via ripgrep declarations.
- `textDocument/references`: exact identifier search over open text and disk.
- `textDocument/implementation`: base-type walk plus on-demand grep; async disk index cached under the user cache dir (`lsp-fastnav/index`), refreshed in the background, at most once a minute.
- Files are capped at 2 MiB; `bin`, `obj`, and `node_modules` are excluded.
- Search is approximate — no semantic resolution.

## How it works

- Open buffers are parsed by the C# extractor from `didOpen`/`didChange` text; the overlay replaces disk content until `didClose`.
- Closed files are found via ripgrep declaration search under the workspace roots.
- The disk index is warmed in the background once the server initializes — including on a cold cache with no index file yet — and refreshed async at most once a minute; implementations also grep on demand.

## Limitations

- C# only.
- Approximate — no semantic resolution, no preprocessor evaluation.
- Files are capped at 2 MiB.
- `bin`, `obj`, and `node_modules` are excluded.
- Requires ripgrep (`rg`) on `PATH`.

## Development

```sh
go test ./...
go vet ./...
gofmt -l .
```

Run `./fastnav` — it speaks LSP over stdio; drive it from an editor.

## Releasing

Releases are cut from milestone branches named `release/X.Y.Z`: work lands there through PRs, and merging the release PR into `main` triggers the Release milestone workflow. It verifies the exact merge commit, re-runs formatting/vet/tests/build on it, creates the annotated `vX.Y.Z` tag, cross-builds linux/darwin/windows amd64/arm64 binaries, publishes `checksums.txt`, and creates a GitHub Release with generated notes. The workflow can also be dispatched manually on `main` with a merged release PR number to retry or backfill a release.

Tagging manually still works and goes through the Release workflow, which validates the tag format and that the tagged commit is on `main`:

```sh
git tag -a v0.1.0 -m "v0.1.0" && git push origin v0.1.0
```

Running the Release workflow manually (`workflow_dispatch`) is a dry run: it builds and uploads artifacts only, with no GitHub Release.

## License

MIT, see [LICENSE](LICENSE).
