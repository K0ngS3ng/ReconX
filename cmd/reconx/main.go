package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/digitalocean/godo"
	"github.com/spf13/cobra"

	"github.com/yourname/reconx/internal/fleet"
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

			timeout := time.Duration(timeoutSec) * time.Second

			token := os.Getenv("DIGITALOCEAN_TOKEN")
			if token == "" || simulate {
				fmt.Printf("SIMULATE: would create %d droplets named %s-01..%02d with image=%s size=%s region=%s\n", count, name, count, image, size, region)
				return nil
			}

			client := godo.NewFromToken(token)
			mgr := fleet.NewManager(client)
			ctx := context.Background()
			ids, err := mgr.CreateWorkers(ctx, name, image, size, region, "", count, timeout)
			if err != nil {
				return err
			}
			fmt.Printf("Created droplets: %v\n", ids)
			for idx := range ids {
				dropletName := fmt.Sprintf("%s-%02d", name, idx+1)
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

	fleetDestroy := &cobra.Command{
		Use:   "destroy [names...]",
		Short: "Destroy droplets by name",
		RunE: func(cmd *cobra.Command, args []string) error {
			simulate, _ := cmd.Flags().GetBool("simulate")
			token := os.Getenv("DIGITALOCEAN_TOKEN")
			if token == "" || simulate {
				fmt.Printf("SIMULATE: would delete droplets: %v\n", args)
				return nil
			}
			client := godo.NewFromToken(token)
			mgr := fleet.NewManager(client)
			ctx := context.Background()
			if err := mgr.DestroyWorkers(ctx, args); err != nil {
				return err
			}
			fmt.Println("deleted specified droplets")
			return nil
		},
	}
	fleetDestroy.Flags().Bool("simulate", true, "simulate actions without calling DigitalOcean API")

	fleetCmd.AddCommand(fleetCreate, fleetDestroy)

	// master and scan (stubs)
	masterStart := &cobra.Command{Use: "master-start", Run: func(cmd *cobra.Command, args []string) { fmt.Println("master start (stub)") }}
	scanRun := &cobra.Command{Use: "scan-run", Run: func(cmd *cobra.Command, args []string) { fmt.Println("scan run (stub)") }}

	root.AddCommand(fleetCmd, masterStart, scanRun)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
