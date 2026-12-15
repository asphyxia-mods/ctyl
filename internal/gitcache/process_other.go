//go:build !unix

package gitcache

import "os/exec"

func configureProcessGroup(cmd *exec.Cmd) {}
