# lsp-fastnav

Standalone C# LSP server: workspace symbols, references, and implementations — a fast companion to Roslyn for any LSP client over stdio.
No .NET SDK needed; requires `rg` (ripgrep) on `PATH`. Put `fastnav` on `PATH` or use its absolute path in `command`.

## Build

```sh
go build -o fastnav ./cmd/fastnav
```

## Use with ttt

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

## Capabilities

- `workspace/symbol`: open-buffer overlay — unsaved `didOpen`/`didChange` text replaces disk until `didClose`; closed files via ripgrep declarations.
- `textDocument/references`: exact identifier search over open text and disk.
- `textDocument/implementation`: base-type walk plus on-demand grep; async disk index cached under the user cache dir (`lsp-fastnav/index`), refreshed in the background, at most once a minute.
- Files are capped at 2 MiB; `bin`, `obj`, and `node_modules` are excluded.
- Search is approximate — no semantic resolution.

## Verify

```sh
go test ./...
```
