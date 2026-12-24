package vcs

import (
	"os/exec"
	"strings"
)

func Run(root string, args ...string) string {
	c := exec.Command("git", args...)
	c.Dir = root
	b, e := c.Output()
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

type Info struct {
	Version, Commit, Branch string
	Dirty                   bool
}

func Detect(root, explicit string, snapshot bool) Info {
	commit := Run(root, "rev-parse", "--short=12", "HEAD")
	branch := Run(root, "rev-parse", "--abbrev-ref", "HEAD")
	tag := Run(root, "describe", "--tags", "--exact-match")
	v := explicit
	if v == "" || v == "auto" {
		v = tag
	}
	if v == "" {
		v = "0.0.0-dev"
		if commit != "" {
			v += "+" + commit
		}
	}
	if snapshot && !strings.Contains(v, "snapshot") {
		v += "-snapshot"
	}
	return Info{Version: v, Commit: commit, Branch: branch, Dirty: Run(root, "status", "--porcelain") != ""}
}
