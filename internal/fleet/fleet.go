package fleet

import (
	"context"
	"fmt"
	"time"

	"github.com/digitalocean/godo"
)

type Manager struct {
	client *godo.Client
}

func NewManager(client *godo.Client) *Manager {
	return &Manager{client: client}
}

// CreateWorkers creates `count` droplets with names prefixed by `namePrefix`.
// imageSlug should be a valid image slug (e.g. "ubuntu-22-04-x64").
// The function waits for droplets to reach "active" state (or times out).
func (m *Manager) CreateWorkers(ctx context.Context, namePrefix, imageSlug, size, region, userData string, count int, timeout time.Duration) ([]int, error) {
	if count <= 0 {
		return nil, fmt.Errorf("count must be > 0")
	}

	createdIDs := make([]int, 0, count)

	for i := 1; i <= count; i++ {
		name := fmt.Sprintf("%s-%02d", namePrefix, i)
		req := &godo.DropletCreateRequest{
			Name:   name,
			Region: region,
			Size:   size,
			Image: godo.DropletCreateImage{
				Slug: imageSlug,
			},
			IPv6:     true,
			UserData: userData,
		}

		d, _, err := m.client.Droplets.Create(ctx, req)
		if err != nil {
			return createdIDs, fmt.Errorf("creating droplet %s: %w", name, err)
		}
		createdIDs = append(createdIDs, d.ID)
	}

	// wait for all droplets to become active
	deadline := time.Now().Add(timeout)
	for _, id := range createdIDs {
		for time.Now().Before(deadline) {
			d, _, err := m.client.Droplets.Get(ctx, id)
			if err != nil {
				return createdIDs, fmt.Errorf("fetching droplet %d: %w", id, err)
			}
			if d.Status == "active" {
				break
			}
			time.Sleep(5 * time.Second)
		}
	}

	return createdIDs, nil
}

// DestroyWorkers deletes droplets by name. If force is true, it will attempt
// to delete without confirmation (this is controlled by caller in CLI/batch usage).
func (m *Manager) DestroyWorkers(ctx context.Context, names []string) error {
	// Build map of name -> id
	droplets, err := m.Instances(ctx)
	if err != nil {
		return err
	}

	nameToID := map[string]int{}
	for _, d := range droplets {
		nameToID[d.Name] = d.ID
	}

	for _, name := range names {
		id, ok := nameToID[name]
		if !ok {
			// try partial match
			found := false
			for _, d := range droplets {
				if d.Name == name {
					id = d.ID
					found = true
					break
				}
			}
			if !found {
				// skip missing
				continue
			}
		}
		_, err := m.client.Droplets.Delete(ctx, id)
		if err != nil {
			return fmt.Errorf("delete droplet %s (id %d): %w", name, id, err)
		}
	}
	return nil
}

// Instances returns a list of droplets in the account.
func (m *Manager) Instances(ctx context.Context) ([]godo.Droplet, error) {
	opt := &godo.ListOptions{PerPage: 200}
	var all []godo.Droplet
	for {
		ds, resp, err := m.client.Droplets.List(ctx, opt)
		if err != nil {
			return nil, err
		}
		all = append(all, ds...)
		if resp.Links == nil || resp.Links.IsLastPage() {
			break
		}
		page, err := resp.Links.CurrentPage()
		if err != nil {
			break
		}
		opt.Page = page + 1
	}
	return all, nil
}

// InstanceIP returns the public IPv4 address for the named droplet, or empty string if not found.
func (m *Manager) InstanceIP(ctx context.Context, name string) (string, error) {
	droplets, err := m.Instances(ctx)
	if err != nil {
		return "", err
	}
	for _, d := range droplets {
		if d.Name == name {
			for _, n := range d.Networks.V4 {
				if n.Type == "public" {
					return n.IPAddress, nil
				}
			}
		}
	}
	return "", nil
}

// InstanceID returns the droplet ID for the given name or -1 if not found.
func (m *Manager) InstanceID(ctx context.Context, name string) (int, error) {
	droplets, err := m.Instances(ctx)
	if err != nil {
		return -1, err
	}
	for _, d := range droplets {
		if d.Name == name {
			return d.ID, nil
		}
	}
	return -1, nil
}
