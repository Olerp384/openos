package cgroups

import (
    "fmt"
    "os"
    "path/filepath"
    "strconv"

    "minioci/internal/oci"
)

// Manager manages container cgroups within a delegated cgroup v2 hierarchy. In rootless mode the
// caller must point root at a subtree for which write permissions were delegated (e.g. via systemd).
type Manager struct {
    root string
}

// NewManager creates a cgroup manager rooted at the provided hierarchy path. The root can point to
// /sys/fs/cgroup or a delegated subtree when running rootless.
func NewManager(root string) (*Manager, error) {
    if root == "" {
        root = "/sys/fs/cgroup"
    }
    if err := os.MkdirAll(root, 0o755); err != nil {
        return nil, fmt.Errorf("cgroups: ensure root: %w", err)
    }
    return &Manager{root: root}, nil
}

// Root returns the backing hierarchy path.
func (m *Manager) Root() string {
    return m.root
}

// Cgroup represents a container-specific cgroup directory.
type Cgroup struct {
    path string
}

// Path returns the absolute filesystem path of the cgroup directory.
func (c *Cgroup) Path() string {
    if c == nil {
        return ""
    }
    return c.path
}

// FromPath constructs a cgroup handle from an existing path.
func FromPath(path string) *Cgroup {
    if path == "" {
        return nil
    }
    return &Cgroup{path: path}
}

func (m *Manager) containerPath(id string) string {
    return filepath.Join(m.root, id)
}

// Container returns a handle to a known container cgroup without modifying it.
func (m *Manager) Container(id string) *Cgroup {
    if id == "" {
        return nil
    }
    return &Cgroup{path: m.containerPath(id)}
}

// CreateContainerCgroup creates (or reuses) the cgroup directory for a container and applies a
// subset of OCI resource limits.
func (m *Manager) CreateContainerCgroup(id string, cfg *oci.Config) (*Cgroup, error) {
    if id == "" {
        return nil, fmt.Errorf("cgroups: container id required")
    }
    path := m.containerPath(id)
    if err := os.MkdirAll(path, 0o755); err != nil {
        return nil, fmt.Errorf("cgroups: create dir: %w", err)
    }
    cg := &Cgroup{path: path}
    if err := cg.applyResources(cfg); err != nil {
        _ = cg.Delete()
        return nil, err
    }
    return cg, nil
}

func (c *Cgroup) applyResources(cfg *oci.Config) error {
    if cfg == nil || cfg.Linux == nil || cfg.Linux.Resources == nil {
        return nil
    }
    res := cfg.Linux.Resources
    if res.CPU != nil {
        quota := res.CPU.Quota
        period := res.CPU.Period
        val := "max"
        if quota > 0 {
            if period == 0 {
                period = 100000
            }
            val = fmt.Sprintf("%d %d", quota, period)
        }
        if err := c.writeFile("cpu.max", val); err != nil {
            return err
        }
    }
    if res.Memory != nil && res.Memory.Limit != nil {
        limitVal := *res.Memory.Limit
        val := "max"
        if limitVal >= 0 {
            val = strconv.FormatInt(limitVal, 10)
        }
        if err := c.writeFile("memory.max", val); err != nil {
            return err
        }
    }
    if res.Pids != nil {
        val := "max"
        if res.Pids.Limit > 0 {
            val = strconv.FormatInt(res.Pids.Limit, 10)
        }
        if err := c.writeFile("pids.max", val); err != nil {
            return err
        }
    }
    return nil
}

// AddProcess moves a process into the container cgroup by writing to cgroup.procs.
func (c *Cgroup) AddProcess(pid int) error {
    if c == nil {
        return fmt.Errorf("cgroups: nil handle")
    }
    data := []byte(strconv.Itoa(pid) + "\n")
    return os.WriteFile(filepath.Join(c.path, "cgroup.procs"), data, 0o644)
}

// Delete removes the cgroup directory. The kernel requires the cgroup to be empty.
func (c *Cgroup) Delete() error {
    if c == nil || c.path == "" {
        return nil
    }
    return os.RemoveAll(c.path)
}

func (c *Cgroup) writeFile(name, value string) error {
    if c == nil {
        return fmt.Errorf("cgroups: nil handle")
    }
    full := filepath.Join(c.path, name)
    return os.WriteFile(full, []byte(value), 0o644)
}
