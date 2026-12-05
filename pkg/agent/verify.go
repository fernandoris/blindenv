package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
)

// Verifier checks that an entry starts an MCP server and lists its tools.
type Verifier interface {
	Verify(ctx context.Context, entry Entry) (tools int, err error)
}

// StdioVerifier starts the launcher with a temporary vault and passphrase, so
// verification never touches the user's vault or keyring.
type StdioVerifier struct {
	Timeout time.Duration
}

// Verify performs the MCP initialize handshake and lists the tools.
func (v StdioVerifier) Verify(ctx context.Context, entry Entry) (int, error) {
	timeout := v.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dir, err := os.MkdirTemp("", "blindenv-verify-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)

	passphrase, err := randomPassphrase()
	if err != nil {
		return 0, err
	}
	vault := filepath.Join(dir, "vault.db")
	env := envWith(os.Environ(), entry.Env)
	env = envWith(env, map[string]string{
		"BLINDENV_VAULT":      vault,
		"BLINDENV_PASSPHRASE": passphrase,
	})

	c, err := client.NewStdioMCPClient(entry.Command, env, entry.Args...)
	if err != nil {
		return 0, fmt.Errorf("start %s: %w", entry.Command, err)
	}
	defer c.Close()

	request := mcp.InitializeRequest{}
	request.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	request.Params.ClientInfo = mcp.Implementation{Name: "blindenv-setup", Version: "1"}
	if _, err := c.Initialize(ctx, request); err != nil {
		return 0, fmt.Errorf("initialize: %w", err)
	}
	tools, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		return 0, fmt.Errorf("list tools: %w", err)
	}
	return len(tools.Tools), nil
}

func randomPassphrase() (string, error) {
	key := make([]byte, 16)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	return hex.EncodeToString(key), nil
}

// envWith returns base with the given keys replaced.
func envWith(base []string, values map[string]string) []string {
	out := make([]string, 0, len(base)+len(values))
	for _, item := range base {
		key, _, ok := strings.Cut(item, "=")
		if ok {
			if _, replace := values[key]; replace {
				continue
			}
		}
		out = append(out, item)
	}
	for key, value := range values {
		out = append(out, key+"="+value)
	}
	return out
}
