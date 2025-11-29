package selinux

import "minioci/internal/log"

// Manager coordinates SELinux labels for containers.
type Manager struct {
    label  string
    logger *log.Logger
}

// NewManager creates a SELinux manager with the desired label.
func NewManager(label string, logger *log.Logger) *Manager {
    return &Manager{label: label, logger: logger}
}

// Reserve prepares an SELinux label for the container. No-op when SELinux is disabled.
func (m *Manager) Reserve() error {
    if m.logger != nil && m.label != "" {
        m.logger.Debugf("selinux: reserving label %s", m.label)
    }
    // TODO: integrate libselinux via go bindings when available.
    return nil
}
