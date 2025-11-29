package state

import (
    "encoding/json"
    "errors"
    "fmt"
    "io/fs"
    "os"
    "path/filepath"
    "sync"
    "time"
)

// Status expresses the lifecycle of a container. Containers are created, then
// transition to running once the init process starts, and finally move to
// stopped (or paused) before their state directory is deleted.
type Status string

const (
    // StatusCreated indicates the container filesystem and metadata are ready but not running.
    StatusCreated Status = "created"
    // StatusRunning indicates the container init process is active.
    StatusRunning Status = "running"
    // StatusStopped indicates the init process has exited and the container can be deleted.
    StatusStopped Status = "stopped"
    // StatusPaused indicates the container tasks are frozen via cgroup freezer.
    StatusPaused Status = "paused"
)

// State captures runtime metadata persisted to disk.
type State struct {
    ID         string            `json:"id"`
    BundlePath string            `json:"bundlePath"`
    RootfsPath string            `json:"rootfsPath"`
    PID        int               `json:"pid"`
    Status     Status            `json:"status"`
    CreatedAt  time.Time         `json:"createdAt"`
    UpdatedAt  time.Time         `json:"updatedAt"`
    Data       map[string]string `json:"data,omitempty"`
}

// OCIState mirrors the JSON structure emitted by the OCI state command.
type OCIState struct {
    ID      string `json:"id"`
    Status  string `json:"status"`
    Pid     int    `json:"pid"`
    Bundle  string `json:"bundle"`
    Rootfs  string `json:"rootfs"`
    Created string `json:"created"`
}

// ToOCIState converts a stored State into its OCI-compatible representation.
func ToOCIState(st *State) *OCIState {
    if st == nil {
        return nil
    }
    created := ""
    if !st.CreatedAt.IsZero() {
        created = st.CreatedAt.UTC().Format(time.RFC3339Nano)
    }
    return &OCIState{
        ID:      st.ID,
        Status:  string(st.Status),
        Pid:     st.PID,
        Bundle:  st.BundlePath,
        Rootfs:  st.RootfsPath,
        Created: created,
    }
}

// ErrNotFound indicates the requested container state does not exist.
var ErrNotFound = errors.New("state: not found")

// Manager persists state objects inside the runtime root.
type Manager struct {
    root string
    mu   sync.Mutex
}

// NewManager prepares a manager rooted at the provided directory.
func NewManager(root string) *Manager {
    if root == "" {
        panic("state: root path must not be empty")
    }
    if err := os.MkdirAll(root, 0o711); err != nil {
        panic(fmt.Sprintf("state: prepare root: %v", err))
    }
    return &Manager{root: root}
}

// Root returns the base directory backing the manager.
func (m *Manager) Root() string {
    return m.root
}

func (m *Manager) statePath(id string) string {
    return filepath.Join(m.root, id, "state.json")
}

// Load reads the state for the given container ID.
func (m *Manager) Load(id string) (*State, error) {
    data, err := os.ReadFile(m.statePath(id))
    if err != nil {
        if errors.Is(err, fs.ErrNotExist) {
            return nil, ErrNotFound
        }
        return nil, fmt.Errorf("read state: %w", err)
    }
    var st State
    if err := json.Unmarshal(data, &st); err != nil {
        return nil, fmt.Errorf("unmarshal state: %w", err)
    }
    return &st, nil
}

// Save writes the state to disk using atomic replacement.
func (m *Manager) Save(st *State) error {
    if st == nil {
        return errors.New("state: nil State")
    }
    if st.ID == "" {
        return errors.New("state: missing container id")
    }
    now := time.Now().UTC()
    if st.CreatedAt.IsZero() {
        st.CreatedAt = now
    }
    st.UpdatedAt = now

    dir := filepath.Dir(m.statePath(st.ID))
    if err := os.MkdirAll(dir, 0o700); err != nil {
        return fmt.Errorf("create state dir: %w", err)
    }
    tmp := filepath.Join(dir, "state.json.tmp")
    data, err := json.MarshalIndent(st, "", "  ")
    if err != nil {
        return fmt.Errorf("marshal state: %w", err)
    }

    m.mu.Lock()
    defer m.mu.Unlock()

    if err := os.WriteFile(tmp, data, 0o600); err != nil {
        return fmt.Errorf("write temp state: %w", err)
    }
    if err := os.Rename(tmp, filepath.Join(dir, "state.json")); err != nil {
        return fmt.Errorf("commit state: %w", err)
    }
    return nil
}

// Delete removes the stored state directory for the container.
func (m *Manager) Delete(id string) error {
    if id == "" {
        return errors.New("state: missing container id")
    }
    dir := filepath.Dir(m.statePath(id))
    if err := os.RemoveAll(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
        return fmt.Errorf("delete state: %w", err)
    }
    return nil
}

// List enumerates all known containers.
func (m *Manager) List() ([]State, error) {
    entries, err := os.ReadDir(m.root)
    if err != nil {
        return nil, fmt.Errorf("read state root: %w", err)
    }
    var items []State
    for _, entry := range entries {
        if !entry.IsDir() {
            continue
        }
        st, err := m.Load(entry.Name())
        if err != nil {
            if errors.Is(err, ErrNotFound) {
                continue
            }
            return nil, err
        }
        items = append(items, *st)
    }
    return items, nil
}
