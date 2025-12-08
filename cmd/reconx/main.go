package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"

	"github.com/yourname/reconx/internal/dashboard"
	"github.com/yourname/reconx/internal/fleet"
	"github.com/yourname/reconx/internal/master"
	"github.com/yourname/reconx/internal/worker"
)

func main() {
	root := &cobra.Command{
		Use:   "reconx",
		Short: "ReconX control CLI (alias for reconctl)",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("reconx - use subcommands. Run --help for details.")
		},
	}

	// fleet subcommands
	fleetCmd := &cobra.Command{Use: "fleet", Short: "Manage worker fleet"}

	fleetCreate := &cobra.Command{
		Use:   "create",
		Short: "Create worker droplets",
		RunE: func(cmd *cobra.Command, args []string) error {
			name, _ := cmd.Flags().GetString("name")
			count, _ := cmd.Flags().GetInt("count")
			image, _ := cmd.Flags().GetString("image")
			size, _ := cmd.Flags().GetString("size")
			region, _ := cmd.Flags().GetString("region")
			timeoutSec, _ := cmd.Flags().GetInt("timeout")
			simulate, _ := cmd.Flags().GetBool("simulate")
			interactive, _ := cmd.Flags().GetBool("interactive")

			timeout := time.Duration(timeoutSec) * time.Second

			// If interactive mode requested, prompt user for values
			if interactive {
				fmt.Println("Interactive mode enabled — prompting for fleet options")
				reader := bufio.NewReader(os.Stdin)
				// prompt for name (show current default)
				curName := name
				if curName == "" {
					curName = "reconx"
				}
				fmt.Printf("Name prefix for droplets [%s]: ", curName)
				n, _ := reader.ReadString('\n')
				n = strings.TrimSpace(n)
				if n != "" {
					name = n
				} else {
					name = curName
				}

				// prompt for count (show current)
				curCount := count
				if curCount <= 0 {
					curCount = 1
				}
				fmt.Printf("Count (number of droplets) [%d]: ", curCount)
				s, _ := reader.ReadString('\n')
				s = strings.TrimSpace(s)
				if s != "" {
					if v, err := strconv.Atoi(s); err == nil {
						count = v
					} else {
						count = curCount
					}
				} else {
					count = curCount
				}

				// prompt for region
				curRegion := region
				if curRegion == "" {
					curRegion = "nyc3"
				}
				fmt.Printf("Region [%s]: ", curRegion)
				r, _ := reader.ReadString('\n')
				r = strings.TrimSpace(r)
				if r != "" {
					region = r
				} else {
					region = curRegion
				}

				// prompt for size
				curSize := size
				if curSize == "" {
					curSize = "s-1vcpu-1gb"
				}
				fmt.Printf("Size [%s]: ", curSize)
				sz, _ := reader.ReadString('\n')
				sz = strings.TrimSpace(sz)
				if sz != "" {
					size = sz
				} else {
					size = curSize
				}

				// prompt for image
				curImage := image
				if curImage == "" {
					curImage = "ubuntu-22-04-x64"
				}
				fmt.Printf("Image [%s]: ", curImage)
				im, _ := reader.ReadString('\n')
				im = strings.TrimSpace(im)
				if im != "" {
					image = im
				} else {
					image = curImage
				}

				// prompt for ssh key path
				fmt.Print("Public SSH key path (will auto-generate if missing) [~/.ssh/id_rsa.pub]: ")
				sk, _ := reader.ReadString('\n')
				sk = strings.TrimSpace(sk)
				if sk != "" {
					_ = cmd.Flags().Set("ssh-key", sk)
				}

				// ask whether to simulate or perform real provisioning
				fmt.Print("Perform real provisioning? (y/N): ")
				yn, _ := reader.ReadString('\n')
				yn = strings.ToLower(strings.TrimSpace(yn))
				if yn == "y" || yn == "yes" {
					_ = cmd.Flags().Set("simulate", "false")
					simulate = false
				} else {
					_ = cmd.Flags().Set("simulate", "true")
					simulate = true
				}
			}

			// token can be provided via flag or env
			flagToken, _ := cmd.Flags().GetString("token")
			token := flagToken
			if token == "" {
				token = os.Getenv("DIGITALOCEAN_TOKEN")
			}

			if simulate {
				fmt.Printf("SIMULATE: would create %d droplets named %s-01..%02d with image=%s size=%s region=%s\n", count, name, count, image, size, region)
				if token == "" {
					fmt.Println("Note: no DIGITALOCEAN_TOKEN provided; to actually create droplets set --token or export DIGITALOCEAN_TOKEN and pass --simulate=false")
				} else {
					fmt.Println("Note: token present but simulation mode enabled; pass --simulate=false to perform real provisioning")
				}
				return nil
			}

			if token == "" {
				return fmt.Errorf("no DigitalOcean token provided; set DIGITALOCEAN_TOKEN or pass --token")
			}

			client := godo.NewFromToken(token)
			mgr := fleet.NewManager(client)
			// verify token by fetching account info
			ctx := context.Background()
			if _, _, err := client.Account.Get(ctx); err != nil {
				return fmt.Errorf("invalid DigitalOcean token or unable to reach API: %w", err)
			}
			sshKeyPath, _ := cmd.Flags().GetString("ssh-key")
			cloudPath, _ := cmd.Flags().GetString("cloud-init")
			userData := ""
			if cloudPath != "" {
				b, err := os.ReadFile(cloudPath)
				if err != nil {
					return fmt.Errorf("reading cloud-init file %s: %w", cloudPath, err)
				}
				userData = string(b)
			}
			ids, err := mgr.CreateWorkers(ctx, name, image, size, region, userData, sshKeyPath, count, timeout)
			if err != nil {
				return fmt.Errorf("creating workers: %w", err)
			}
			fmt.Printf("Created droplets: %v\n", ids)
			// record created droplets into state file
			for idx, id := range ids {
				dropletName := fmt.Sprintf("%s-%02d", name, idx+1)
				if err := mgr.AddManaged(dropletName, id); err != nil {
					fmt.Printf("warning: failed to record %s: %v\n", dropletName, err)
				}
				ip, _ := mgr.InstanceIP(ctx, dropletName)
				if ip != "" {
					fmt.Printf("%s -> %s\n", dropletName, ip)
				}
			}
			return nil
		},
	}
	fleetCreate.Flags().StringP("name", "n", "reconx", "name prefix for droplets")
	fleetCreate.Flags().IntP("count", "c", 1, "number of droplets to create")
	fleetCreate.Flags().StringP("image", "i", "ubuntu-22-04-x64", "image slug")
	fleetCreate.Flags().StringP("size", "s", "s-1vcpu-1gb", "size slug")
	fleetCreate.Flags().StringP("region", "r", "nyc3", "region slug")
	fleetCreate.Flags().IntP("timeout", "t", 300, "timeout seconds to wait for droplets to become active")
	fleetCreate.Flags().Bool("simulate", true, "simulate actions without calling DigitalOcean API")
	fleetCreate.Flags().Bool("interactive", true, "prompt interactively for create options (default true)")
	fleetCreate.Flags().String("ssh-key", "", "path to public SSH key to add/use for droplets")
	fleetCreate.Flags().String("cloud-init", "scripts/cloud_init.yaml", "path to cloud-init YAML to use for droplet user-data")
	fleetCreate.Flags().String("token", "", "DigitalOcean API token (overrides DIGITALOCEAN_TOKEN env)")

	fleetDestroy := &cobra.Command{
		Use:   "destroy [names...]",
		Short: "Destroy droplets by name",
		RunE: func(cmd *cobra.Command, args []string) error {
			simulate, _ := cmd.Flags().GetBool("simulate")
			flagToken, _ := cmd.Flags().GetString("token")
			token := flagToken
			if token == "" {
				token = os.Getenv("DIGITALOCEAN_TOKEN")
			}

			// if no args provided, attempt to delete managed instances from state
			if len(args) == 0 {
				names, err := fleet.NewManager(nil).ManagedNames()
				if err != nil {
					fmt.Printf("failed to read managed names: %v\n", err)
				} else {
					args = append(args, names...)
				}
			}

			if simulate {
				fmt.Printf("SIMULATE: would delete droplets: %v\n", args)
				if token == "" {
					fmt.Println("Note: no DIGITALOCEAN_TOKEN provided; to actually delete droplets set --token or export DIGITALOCEAN_TOKEN and pass --simulate=false")
				} else {
					fmt.Println("Note: token present but simulation mode enabled; pass --simulate=false to perform real deletion")
				}
				return nil
			}

			if token == "" {
				return fmt.Errorf("no DigitalOcean token provided; set DIGITALOCEAN_TOKEN or pass --token")
			}

			client := godo.NewFromToken(token)
			mgr := fleet.NewManager(client)
			ctx := context.Background()
			if _, _, err := client.Account.Get(ctx); err != nil {
				return fmt.Errorf("invalid DigitalOcean token or unable to reach API: %w", err)
			}
			if err := mgr.DestroyWorkers(ctx, args); err != nil {
				return fmt.Errorf("destroy workers: %w", err)
			}
			// remove from state
			if err := mgr.RemoveManaged(args); err != nil {
				fmt.Printf("warning: failed to update state: %v\n", err)
			}
			fmt.Println("deleted specified droplets")
			return nil
		},
	}
	fleetDestroy.Flags().Bool("simulate", true, "simulate actions without calling DigitalOcean API")
	fleetDestroy.Flags().String("token", "", "DigitalOcean API token (overrides DIGITALOCEAN_TOKEN env)")

	fleetCmd.AddCommand(fleetCreate, fleetDestroy)

	// ssh into managed droplet
	fleetSsh := &cobra.Command{
		Use:   "ssh [name]",
		Short: "SSH into a managed droplet",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			token, _ := cmd.Flags().GetString("token")
			ipFlag, _ := cmd.Flags().GetString("ip")
			keyPath, _ := cmd.Flags().GetString("key")
			user, _ := cmd.Flags().GetString("user")
			port, _ := cmd.Flags().GetInt("port")

			var ip string
			if ipFlag != "" {
				ip = ipFlag
			} else {
				if token != "" {
					client := godo.NewFromToken(token)
					mgr := fleet.NewManager(client)
					var err error
					ip, err = mgr.InstanceIP(context.Background(), name)
					if err != nil {
						return fmt.Errorf("fetching IP for %s: %w", name, err)
					}
					if ip == "" {
						return fmt.Errorf("no public IP found for %s", name)
					}
				} else {
					// no token and no explicit IP => try reading state to provide helpful message
					mgr := fleet.NewManager(nil)
					inst, err := mgr.ManagedInstances()
					if err != nil {
						return fmt.Errorf("reading managed state: %w", err)
					}
					if _, ok := inst[name]; ok {
						return fmt.Errorf("no token provided; cannot resolve IP for %s. Provide --token or --ip", name)
					}
					return fmt.Errorf("%s not found in managed state", name)
				}
			}

			if keyPath == "" {
				keyPath = "~/.ssh/id_rsa"
			}
			// expand ~
			if strings.HasPrefix(keyPath, "~/") {
				if h, err := os.UserHomeDir(); err == nil {
					keyPath = filepath.Join(h, strings.TrimPrefix(keyPath, "~/"))
				}
			}

			sshArgs := []string{"-i", keyPath, "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", fmt.Sprintf("%s@%s", user, ip), "-p", strconv.Itoa(port)}
			sshCmd := exec.Command("ssh", sshArgs...)
			sshCmd.Stdin = os.Stdin
			sshCmd.Stdout = os.Stdout
			sshCmd.Stderr = os.Stderr
			return sshCmd.Run()
		},
	}
	fleetSsh.Flags().String("token", "", "DigitalOcean API token (overrides DIGITALOCEAN_TOKEN env)")
	fleetSsh.Flags().String("ip", "", "explicit IP address to SSH to (skip DO API lookup)")
	fleetSsh.Flags().String("key", "", "path to private SSH key (default ~/.ssh/id_rsa)")
	fleetSsh.Flags().String("user", "root", "username for SSH (default root)")
	fleetSsh.Flags().Int("port", 22, "SSH port")
	fleetCmd.AddCommand(fleetSsh)

	fleetList := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List droplets managed by reconx (state file)",
		RunE: func(cmd *cobra.Command, args []string) error {
			token, _ := cmd.Flags().GetString("token")
			simulate, _ := cmd.Flags().GetBool("simulate")
			destroy, _ := cmd.Flags().GetBool("destroy")
			force, _ := cmd.Flags().GetBool("force")

			if token == "" {
				token = os.Getenv("DIGITALOCEAN_TOKEN")
			}

			mgr := fleet.NewManager(nil)
			names, err := mgr.ManagedNames()
			if err != nil {
				return fmt.Errorf("reading managed names: %w", err)
			}
			if len(names) == 0 {
				fmt.Println("No managed droplets recorded in state.")
				return nil
			}

			// If token provided, create a client to fetch IPs
			var client *godo.Client
			if token != "" {
				client = godo.NewFromToken(token)
			}

			fmt.Printf("%-25s %-10s %-15s\n", "NAME", "ID", "IP")
			var toDelete []string
			instMap, err := mgr.ManagedInstances()
			if err != nil {
				return fmt.Errorf("reading managed instances: %w", err)
			}
			for name, id := range instMap {
				ip := ""
				if client != nil {
					c := fleet.NewManager(client)
					ip, _ = c.InstanceIP(context.Background(), name)
				}
				fmt.Printf("%-25s %-10d %-15s\n", name, id, ip)
				toDelete = append(toDelete, name)
			}

			if destroy {
				if simulate {
					fmt.Printf("SIMULATE: would delete %d managed droplets\n", len(toDelete))
					return nil
				}
				if token == "" {
					return fmt.Errorf("no DigitalOcean token provided; set --token or DIGITALOCEAN_TOKEN to perform deletion")
				}
				if !force {
					// confirm
					fmt.Printf("About to delete %d droplets. Type 'yes' to confirm: ", len(toDelete))
					var resp string
					fmt.Scanln(&resp)
					if strings.ToLower(strings.TrimSpace(resp)) != "yes" {
						fmt.Println("aborted")
						return nil
					}
				}
				client := godo.NewFromToken(token)
				fm := fleet.NewManager(client)
				ctx := context.Background()
				if err := fm.DestroyWorkers(ctx, toDelete); err != nil {
					return fmt.Errorf("destroy workers: %w", err)
				}
				if err := fm.RemoveManaged(toDelete); err != nil {
					fmt.Printf("warning: failed to update state: %v\n", err)
				}
				fmt.Println("deleted specified droplets")
			}

			return nil
		},
	}
	fleetList.Flags().String("token", "", "DigitalOcean API token (overrides DIGITALOCEAN_TOKEN env)")
	fleetList.Flags().Bool("destroy", false, "destroy managed droplets listed")
	fleetList.Flags().Bool("simulate", true, "simulate destructive actions (default true)")
	fleetList.Flags().Bool("force", false, "skip confirmation when destroying")
	fleetCmd.AddCommand(fleetList)

	// master: start API + dashboard on configurable ports
	masterStart := &cobra.Command{
		Use:   "master",
		Short: "Start master API and dashboard",
		Run: func(cmd *cobra.Command, args []string) {
			apiPort, _ := cmd.Flags().GetString("api-port")
			uiPort, _ := cmd.Flags().GetString("ui-port")

			// allow env fallback
			if v := os.Getenv("API_PORT"); v != "" {
				apiPort = v
			}
			if v := os.Getenv("DASHBOARD_PORT"); v != "" {
				uiPort = v
			}

			api := master.NewServer()

			ui := gin.New()
			dashboard.RegisterRoutes(ui)

			log.Printf("starting API server on %s", apiPort)
			go func() {
				if err := api.Run(apiPort); err != nil {
					log.Fatalf("api server exited: %v", err)
				}
			}()

			log.Printf("starting dashboard server on %s", uiPort)
			if err := ui.Run(uiPort); err != nil {
				log.Fatalf("dashboard server exited: %v", err)
			}
		},
	}
	masterStart.Flags().String("api-port", ":8080", "API bind address or :port")
	masterStart.Flags().String("ui-port", ":8081", "Dashboard bind address or :port")

	// worker: run a worker agent (blocking)
	workerCmd := &cobra.Command{
		Use:   "worker",
		Short: "Run a worker agent",
		Run: func(cmd *cobra.Command, args []string) {
			log.Println("starting worker agent")
			worker.RunAgent()
		},
	}

	// keep scan-run stub for future use
	scanRun := &cobra.Command{Use: "scan-run", Run: func(cmd *cobra.Command, args []string) { fmt.Println("scan run (stub)") }}

	root.AddCommand(fleetCmd, masterStart, workerCmd, scanRun)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
