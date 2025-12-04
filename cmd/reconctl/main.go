package main

import (
    "fmt"
    "os"

    "github.com/spf13/cobra"
)

func main() {
    root := &cobra.Command{
        Use:   "reconctl",
        Short: "ReconX control CLI",
        Run: func(cmd *cobra.Command, args []string) {
            fmt.Println("reconctl - use subcommands. Run --help for details.")
        },
    }

    // fleet subcommands
    fleetCmd := &cobra.Command{Use: "fleet", Short: "Manage worker fleet"}
    fleetCreate := &cobra.Command{Use: "create", Run: func(cmd *cobra.Command, args []string) { fmt.Println("fleet create (stub)") }}
    fleetDestroy := &cobra.Command{Use: "destroy", Run: func(cmd *cobra.Command, args []string) { fmt.Println("fleet destroy (stub)") }}
    fleetCmd.AddCommand(fleetCreate, fleetDestroy)

    // master and scan
    masterStart := &cobra.Command{Use: "master-start", Run: func(cmd *cobra.Command, args []string) { fmt.Println("master start (stub)") }}
    scanRun := &cobra.Command{Use: "scan-run", Run: func(cmd *cobra.Command, args []string) { fmt.Println("scan run (stub)") }}

    root.AddCommand(fleetCmd, masterStart, scanRun)

    if err := root.Execute(); err != nil {
        os.Exit(1)
    }
}
package main

import (
    "fmt"
    "os"

    "github.com/spf13/cobra"
)

func main() {
    root := &cobra.Command{
        Use:   "reconctl",
        Short: "ReconX control CLI",
        Run: func(cmd *cobra.Command, args []string) {
            fmt.Println("reconctl - use subcommands. Run --help for details.")
        },
    }

    // fleet subcommands
    fleetCmd := &cobra.Command{Use: "fleet", Short: "Manage worker fleet"}
    fleetCreate := &cobra.Command{Use: "create", Run: func(cmd *cobra.Command, args []string) { fmt.Println("fleet create (stub)") }}
    fleetDestroy := &cobra.Command{Use: "destroy", Run: func(cmd *cobra.Command, args []string) { fmt.Println("fleet destroy (stub)") }}
    fleetCmd.AddCommand(fleetCreate, fleetDestroy)

    // master and scan
    masterStart := &cobra.Command{Use: "master-start", Run: func(cmd *cobra.Command, args []string) { fmt.Println("master start (stub)") }}
    scanRun := &cobra.Command{Use: "scan-run", Run: func(cmd *cobra.Command, args []string) { fmt.Println("scan run (stub)") }}

    root.AddCommand(fleetCmd, masterStart, scanRun)

    if err := root.Execute(); err != nil {
        os.Exit(1)
    }
package main

import (
    "fmt"
    "os"

    "github.com/spf13/cobra"
)

func main() {
    root := &cobra.Command{
        Use:   "reconctl",
        Short: "ReconX control CLI",
        Run: func(cmd *cobra.Command, args []string) {
            fmt.Println("reconctl - use subcommands. Run --help for details.")
        },
    }

    // fleet subcommands
    fleetCmd := &cobra.Command{Use: "fleet", Short: "Manage worker fleet"}
    fleetCreate := &cobra.Command{Use: "create", Run: func(cmd *cobra.Command, args []string) { fmt.Println("fleet create (stub)") }}
    fleetDestroy := &cobra.Command{Use: "destroy", Run: func(cmd *cobra.Command, args []string) { fmt.Println("fleet destroy (stub)") }}
    fleetCmd.AddCommand(fleetCreate, fleetDestroy)

    // master and scan
    masterStart := &cobra.Command{Use: "master-start", Run: func(cmd *cobra.Command, args []string) { fmt.Println("master start (stub)") }}
    scanRun := &cobra.Command{Use: "scan-run", Run: func(cmd *cobra.Command, args []string) { fmt.Println("scan run (stub)") }}

    root.AddCommand(fleetCmd, masterStart, scanRun)

    if err := root.Execute(); err != nil {
        os.Exit(1)
    }
}
