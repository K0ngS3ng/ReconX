package fleet

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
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
// CreateWorkers creates `count` droplets with names prefixed by `namePrefix`.
// If sshPubKeyPath is a path to a public key file, it will be added (or reused)
// in the account and injected into created droplets.
func (m *Manager) CreateWorkers(ctx context.Context, namePrefix, imageSlug, size, region, userData, sshPubKeyPath string, count int, timeout time.Duration) ([]int, error) {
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

		// If ssh key path provided, ensure it's available in account and attach
		if sshPubKeyPath != "" {
			keyID, err := m.ensureSSHKey(ctx, sshPubKeyPath, name+"-key")
			if err != nil {
				return createdIDs, fmt.Errorf("ensuring ssh key: %w", err)
			}
			req.SSHKeys = []godo.DropletCreateSSHKey{{ID: keyID}}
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

// ensureSSHKey will try to create the given public key in the DigitalOcean account.
// If a key with the same fingerprint already exists it returns the existing key ID.
func (m *Manager) ensureSSHKey(ctx context.Context, pubKeyPath, name string) (int, error) {
	// Expand ~ in path
	pubKeyPath = expandPath(pubKeyPath)

	pubPath := pubKeyPath
	privPath := strings.TrimSuffix(pubKeyPath, ".pub")
	if !strings.HasSuffix(pubKeyPath, ".pub") {
		pubPath = pubKeyPath + ".pub"
		privPath = pubKeyPath
	}

	b, err := ioutil.ReadFile(pubPath)
	if err != nil {
		if os.IsNotExist(err) {
			// generate keypair
			if err := generateSSHKeyPair(privPath, pubPath); err != nil {
				return 0, fmt.Errorf("generating ssh keypair: %w", err)
			}
			b, err = ioutil.ReadFile(pubPath)
			if err != nil {
				return 0, fmt.Errorf("reading generated public key: %w", err)
			}
		} else {
			return 0, fmt.Errorf("reading public key: %w", err)
		}
	}

	fp, err := pubkeyFingerprint(b)
	if err != nil {
		return 0, fmt.Errorf("computing fingerprint: %w", err)
	}

	// Try to find existing key by fingerprint
	opt := &godo.ListOptions{PerPage: 200}
	for {
		keys, resp, err := m.client.Keys.List(ctx, opt)
		if err != nil {
			return 0, err
		}
		for _, k := range keys {
			if k.Fingerprint == fp {
				return k.ID, nil
			}
		}
		if resp.Links == nil || resp.Links.IsLastPage() {
			break
		}
		page, _ := resp.Links.CurrentPage()
		opt.Page = page + 1
	}

	// Create new key
	req := &godo.KeyCreateRequest{Name: name, PublicKey: string(b)}
	k, _, err := m.client.Keys.Create(ctx, req)
	if err != nil {
		return 0, err
	}
	return k.ID, nil
}

func pubkeyFingerprint(pub []byte) (string, error) {
	pk, _, _, _, err := ssh.ParseAuthorizedKey(pub)
	if err != nil {
		return "", err
	}
	h := md5.Sum(pk.Marshal())
	parts := make([]string, 0, len(h))
	for _, b := range h {
		parts = append(parts, fmt.Sprintf("%02x", b))
	}
	return strings.Join(parts, ":"), nil
}

func expandPath(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, strings.TrimPrefix(p, "~/"))
		}
	}
	return p
}

func generateSSHKeyPair(privPath, pubPath string) error {
	// ensure dir exists
	dir := filepath.Dir(privPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	// generate RSA key
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}

	// encode private key
	privBytes := x509.MarshalPKCS1PrivateKey(key)
	privPem := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: privBytes}
	if err := ioutil.WriteFile(privPath, pem.EncodeToMemory(privPem), 0600); err != nil {
		return err
	}

	// generate public key in authorized_keys format
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		return err
	}
	pubBytes := ssh.MarshalAuthorizedKey(pub)
	if err := ioutil.WriteFile(pubPath, pubBytes, 0644); err != nil {
		return err
	}

	return nil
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

// Fleet state persisted to a JSON file to track managed droplets created by this tool.
type FleetState struct {
	Instances map[string]int `json:"instances"`
}

func (m *Manager) stateFilePath() string {
	// default path; can be adjusted later or made configurable
	return "config/fleet-state.json"
}

func (m *Manager) loadState() (*FleetState, error) {
	path := m.stateFilePath()
	b, err := ioutil.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &FleetState{Instances: map[string]int{}}, nil
		}
		return nil, err
	}
	var st FleetState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	if st.Instances == nil {
		st.Instances = map[string]int{}
	}
	return &st, nil
}

func (m *Manager) saveState(st *FleetState) error {
	path := m.stateFilePath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile(path, b, 0644)
}

func (m *Manager) AddManaged(name string, id int) error {
	st, err := m.loadState()
	if err != nil {
		return err
	}
	st.Instances[name] = id
	return m.saveState(st)
}

func (m *Manager) RemoveManaged(names []string) error {
	st, err := m.loadState()
	if err != nil {
		return err
	}
	for _, n := range names {
		delete(st.Instances, n)
	}
	return m.saveState(st)
}

func (m *Manager) ManagedNames() ([]string, error) {
	st, err := m.loadState()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(st.Instances))
	for n := range st.Instances {
		names = append(names, n)
	}
	return names, nil
}

// ManagedInstances returns the map of name->id for droplets recorded in the state file.
func (m *Manager) ManagedInstances() (map[string]int, error) {
	st, err := m.loadState()
	if err != nil {
		return nil, err
	}
	// return a copy to avoid external mutation
	out := make(map[string]int, len(st.Instances))
	for k, v := range st.Instances {
		out[k] = v
	}
	return out, nil
}
