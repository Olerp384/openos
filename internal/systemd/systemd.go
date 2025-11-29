package systemd

import (
    "errors"
    "fmt"
    "net"
    "os"
    "path/filepath"
    "time"
)

// ErrUnavailable indicates that systemd does not appear to be running or accepting DBus connections.
var ErrUnavailable = errors.New("systemd: unavailable")

// ErrNotSupported indicates scope creation is not yet fully implemented. The API is present so that
// future work can replace the placeholder with a real DBus client without touching runtime callers.
var ErrNotSupported = errors.New("systemd: scope creation not yet supported")

// Client is a lightweight wrapper around the systemd DBus private socket. The current implementation
// performs availability checks and outlines where StartTransientUnit should be invoked.
type Client struct {
    userMode bool
    socket   string
}

// NewClient creates a client for either the system or user mode systemd instance.
func NewClient(userMode bool) (*Client, error) {
    socket := systemSocket(userMode)
    if socket == "" {
        return nil, ErrUnavailable
    }
    if _, err := os.Stat(socket); err != nil {
        return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
    }
    return &Client{userMode: userMode, socket: socket}, nil
}

func systemSocket(user bool) string {
    if user {
        if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
            return filepath.Join(runtimeDir, "systemd", "private")
        }
        return ""
    }
    return "/run/systemd/private"
}

// CreateScope should issue the StartTransientUnit call over DBus to create a scope unit tracking the
// provided PIDs. The current implementation only validates input and checks that the DBus socket is
// reachable, returning ErrNotSupported so callers can gracefully skip systemd integration on hosts
// where it is not configured a yet.
func (c *Client) CreateScope(name string, pids []uint32, properties map[string]interface{}) error {
    if c == nil {
        return nil
    }
    if name == "" {
        return fmt.Errorf("systemd: scope name is required")
    }
    if len(pids) == 0 {
        return fmt.Errorf("systemd: at least one pid required")
    }
    conn, err := net.DialTimeout("unix", c.socket, time.Second)
    if err != nil {
        return fmt.Errorf("%w: %v", ErrUnavailable, err)
    }
    conn.Close()
    // TODO: send org.freedesktop.systemd1.Manager.StartTransientUnit with the scope properties and
    // AttachProcesses. This requires encoding the DBus message and handling replies/activations.
    return ErrNotSupported
}
