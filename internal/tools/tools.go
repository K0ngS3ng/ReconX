package tools

import (
	"os/exec"
)

// ToolResult contains the output of an external tool invocation.
type ToolResult struct {
	Stdout string
	Stderr string
	Err    error
}

func runCmd(name string, args ...string) (*ToolResult, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	res := &ToolResult{Stdout: string(out), Stderr: "", Err: err}
	return res, err
}

func RunAlterX(args ...string) (*ToolResult, error) {
	return runCmd("alterx", args...)
}

func RunSubfinder(args ...string) (*ToolResult, error) {
	return runCmd("subfinder", args...)
}

func RunPureDNS(args ...string) (*ToolResult, error) {
	return runCmd("puredns", args...)
}

func RunMassDNS(args ...string) (*ToolResult, error) {
	return runCmd("massdns", args...)
}

func RunGoaltDNS(args ...string) (*ToolResult, error) {
	return runCmd("goaltdns", args...)
}
