package fleet
package fleet

import (
    "context"

    "github.com/digitalocean/godo"
)

type Manager struct {
    client *godo.Client
}

func NewManager(client *godo.Client) *Manager {
    return &Manager{client: client}
}

// CreateWorkers is a stub for creating droplets.
func (m *Manager) CreateWorkers(ctx context.Context, size int) error {
    _ = size
    // TODO: implement droplet creation using m.client
    return nil
}

// DestroyWorkers is a stub for destroying droplets.
func (m *Manager) DestroyWorkers(ctx context.Context) error {
    // TODO
    return nil
}
