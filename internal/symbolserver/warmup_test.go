package symbolserver

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/AlexeyShirshov/lsp-fastnav/internal/jsonrpc"
	"github.com/AlexeyShirshov/lsp-fastnav/internal/lsp"
	"github.com/AlexeyShirshov/lsp-fastnav/internal/symbolindex"
)

// TestInitializeWarmsImplementationIndexOnColdCache proves the auto-warmup
// transferred from ttt#2084: a successful initialize starts the background
// disk scan even when no cache file exists yet, so the first implementations
// query after warm-up resolves transitive base types from the index instead
// of paying the on-demand grep fallback (which sees direct candidates only).
func TestInitializeWarmsImplementationIndexOnColdCache(t *testing.T) {
	root := t.TempDir()
	for file, text := range map[string]string{
		"Base.cs":    "interface ITarget {}",
		"Derived.cs": "class Derived\n    : Parent\n{}",
		"Direct.cs":  "class Direct : ITarget {}",
		"Parent.cs":  "class Parent : IChild {}",
		"Sub.cs":     "interface IChild : ITarget {}",
	} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cacheDir := t.TempDir()
	storePath := symbolindex.StorePath(cacheDir, []string{root})
	if _, err := os.Stat(storePath); !os.IsNotExist(err) {
		t.Fatalf("cold cache precondition: stat store = %v, want not-exist", err)
	}

	clientInReader, clientInWriter := io.Pipe()
	serverOutReader, serverOutWriter := io.Pipe()
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- Serve(clientInReader, serverOutWriter, cacheDir)
	}()
	t.Cleanup(func() {
		_ = clientInWriter.Close()
		_ = clientInReader.Close()
		_ = serverOutWriter.Close()
		_ = serverOutReader.Close()
	})

	client := jsonrpc.NewCodec(nil, clientInWriter)
	replies := jsonrpc.NewCodec(serverOutReader, nil)
	send := func(id, method string, params any) {
		t.Helper()
		msg := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
		if id != "" {
			msg["id"] = id
		}
		if err := client.Send(msg); err != nil {
			t.Fatal(err)
		}
	}
	receive := func(id string) jsonrpc.Message {
		t.Helper()
		msg, err := replies.Receive()
		if err != nil {
			t.Fatalf("receive %s: %v", id, err)
		}
		if string(msg.ID) != `"`+id+`"` {
			t.Fatalf("reply id=%s, want %q", msg.ID, id)
		}
		return msg
	}

	send("init", "initialize", map[string]any{
		"workspaceFolders": []map[string]string{{"uri": lsp.FileURI(root)}},
	})
	if msg := receive("init"); msg.Error != nil {
		t.Fatalf("initialize: %v", msg.Error)
	}
	send("", "initialized", nil)
	source := filepath.Join(root, "Base.cs")
	send("", "textDocument/didOpen", map[string]any{"textDocument": document{
		URI:     lsp.FileURI(source),
		Version: 1,
		Text:    "interface ITarget {}",
	}})

	// Deterministic sync point: the background scan queues its records on
	// the updates channel before saving the store, so once the store file
	// exists the next implementations query applies the warmed records.
	deadline := time.Now().Add(10 * time.Second)
	for {
		if info, err := os.Stat(storePath); err == nil && info.Mode().IsRegular() {
			break
		}
		select {
		case err := <-serveErr:
			t.Fatalf("server exited before warm-up completed: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for initialize to warm the cold implementation index")
		}
		time.Sleep(10 * time.Millisecond)
	}

	send("impl", "textDocument/implementation", map[string]any{
		"textDocument": map[string]string{"uri": lsp.FileURI(source)},
		"position":     lsp.Position{Character: 11},
	})
	msg := receive("impl")
	if msg.Error != nil {
		t.Fatalf("implementation: %v", msg.Error)
	}
	var locations []lsp.Location
	if err := json.Unmarshal(msg.Result, &locations); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, loc := range locations {
		names = append(names, filepath.Base(lsp.URIToPath(loc.URI)))
	}
	if want := []string{"Derived.cs", "Direct.cs", "Parent.cs"}; !slices.Equal(names, want) {
		t.Fatalf("warmed implementation query returned %v, want %v", names, want)
	}

	send("stop", "shutdown", nil)
	if msg := receive("stop"); msg.Error != nil {
		t.Fatalf("shutdown: %v", msg.Error)
	}
	send("", "exit", nil)
	select {
	case err := <-serveErr:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not exit after shutdown/exit")
	}
}
