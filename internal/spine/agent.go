package spine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Agents are the coding agents that can write the links file. Each runs without
// a person at the keyboard, in the sysdef folder, with the skill as its prompt.
var Agents = []string{"claude", "codex"}

// RunAgent shells out to a coding agent and streams its output. The agent may
// write inside the sysdef folder and run this binary, nothing more.
func RunAgent(agent, root, modelName string) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	prompt := Skill + fmt.Sprintf("\n## This run\n\nThe sysdef folder is `%s`, which is your working directory.\nThe `sysdef` command is at `%s`; run it by that path.\n", abs, exe)

	var cmd *exec.Cmd
	switch agent {
	case "claude":
		args := []string{"-p", "--permission-mode", "acceptEdits",
			"--allowedTools", "Read", "Glob", "Grep", "Write", "Edit", "Bash(" + exe + ":*)"}
		if modelName != "" {
			args = append(args, "--model", modelName)
		}
		cmd = exec.Command("claude", args...)
	case "codex":
		args := []string{"exec", "--sandbox", "workspace-write", "--skip-git-repo-check", "-C", abs}
		if modelName != "" {
			args = append(args, "--model", modelName)
		}
		cmd = exec.Command("codex", append(args, "-")...)
	default:
		return fmt.Errorf("unknown agent %q (expected one of: %s)", agent, strings.Join(Agents, ", "))
	}
	if _, err := exec.LookPath(cmd.Args[0]); err != nil {
		return fmt.Errorf("%s is not installed or not on PATH", cmd.Args[0])
	}
	cmd.Dir = abs
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", agent, err)
	}
	return nil
}
