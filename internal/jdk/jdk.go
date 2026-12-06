// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

// Package jdk runs the tools of a JDK 8 (javac, java, javap) for the
// generators of the module's class files and test fixtures.
//
// JDK 8 is the last whose javac writes every class-file version from 45.3
// (Java 1.1) to 50 (Java 6) and still emits jsr/ret subroutines. The JDK
// is the one the JDK8 environment variable names, if it is set, or else
// that of [Image] in a Docker container, in which the module's directory
// has the same path as on the host.
package jdk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Image is the Docker image of the JDK 8 the generators use.
const Image = "eclipse-temurin:8-jdk@sha256:40b8d68dd99282f58915876835551df5747893d4e4c9c371f2ba1872807057c3"

// home is the JDK's directory in Image.
const home = "/opt/java/openjdk"

// A JDK runs JDK tools: on the host or in a container.
type JDK struct {
	ctx       context.Context
	home      string // the host JDK's directory, or "" for a container
	container string
	root      string
}

// Start returns a JDK 8 whose tools can read and write the directory of
// the module that holds the working directory. Close releases it.
func Start(ctx context.Context) (*JDK, error) {
	root, err := ModuleRoot()
	if err != nil {
		return nil, err
	}
	if h := os.Getenv("JDK8"); h != "" {
		return &JDK{ctx: ctx, home: h, root: root}, nil
	}
	args := []string{"run", "--detach", "--rm", "--volume", root + ":" + root}
	if uid := os.Getuid(); uid >= 0 {
		// Files the tools write belong to the user.
		args = append(args, "--user", fmt.Sprintf("%d:%d", uid, os.Getgid()))
	}
	args = append(args, Image, "sleep", "infinity")
	out, err := exec.CommandContext(ctx, "docker", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("starting %s: %w%s", Image, err, stderr(err))
	}
	return &JDK{ctx: ctx, container: strings.TrimSpace(string(out)), root: root}, nil
}

// Close stops the JDK's container, if it has one.
func (j *JDK) Close() error {
	if j.container == "" {
		return nil
	}
	// Not j.ctx: the container must go even if the run was cancelled.
	out, err := exec.Command("docker", "rm", "--force", j.container).CombinedOutput()
	if err != nil {
		return fmt.Errorf("stopping the JDK container: %w: %s", err, out)
	}
	return nil
}

// ModuleRoot returns the directory of the go.mod file that governs the
// working directory, with symbolic links resolved.
func ModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return "", err
	}
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("no go.mod above %s", dir)
		}
		d = parent
	}
}

// ClassPath joins paths into a class path for the JDK's platform.
func (j *JDK) ClassPath(paths ...string) string {
	if j.home != "" {
		return strings.Join(paths, string(filepath.ListSeparator))
	}
	return strings.Join(paths, ":")
}

// Command returns the command that runs a JDK tool with args in dir, a
// directory of the module.
func (j *JDK) Command(dir, tool string, args ...string) (*exec.Cmd, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if j.home != "" {
		c := exec.CommandContext(j.ctx, filepath.Join(j.home, "bin", tool), args...)
		c.Dir = dir
		return c, nil
	}
	if rel, err := filepath.Rel(j.root, dir); err != nil || !filepath.IsLocal(rel) && rel != "." {
		return nil, fmt.Errorf("%s is outside the module at %s", dir, j.root)
	}
	a := append([]string{"exec", "--workdir", dir, j.container, home + "/bin/" + tool}, args...)
	return exec.CommandContext(j.ctx, "docker", a...), nil
}

// Run runs a JDK tool with args in dir, reporting its output but for
// javac's notes. The error of a failed run includes its output.
func (j *JDK) Run(dir, tool string, args ...string) error {
	c, err := j.Command(dir, tool, args...)
	if err != nil {
		return err
	}
	out, err := c.CombinedOutput()
	var shown []string
	for line := range strings.Lines(string(out)) {
		if !strings.HasPrefix(line, "Note: ") {
			shown = append(shown, line)
		}
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w\n%s", tool, strings.Join(args, " "), err, strings.Join(shown, ""))
	}
	_, err = os.Stderr.WriteString(strings.Join(shown, ""))
	return err
}

// Output runs a JDK tool with args in dir and returns what it writes to
// standard output and standard error, and its exit status. The error is
// for a tool that could not be run, not one that failed.
func (j *JDK) Output(dir, tool string, args ...string) (stdout, stderr []byte, exit int, err error) {
	c, err := j.Command(dir, tool, args...)
	if err != nil {
		return nil, nil, 0, err
	}
	var o, e bytes.Buffer
	c.Stdout, c.Stderr = &o, &e
	err = c.Run()
	if x, ok := errors.AsType[*exec.ExitError](err); ok && x.ExitCode() >= 0 {
		return o.Bytes(), e.Bytes(), x.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, 0, fmt.Errorf("%s %s: %w", tool, strings.Join(args, " "), err)
	}
	return o.Bytes(), e.Bytes(), 0, nil
}

// stderr returns what a failed command wrote to standard error, as a
// suffix for its error.
func stderr(err error) string {
	if x, ok := errors.AsType[*exec.ExitError](err); ok && len(x.Stderr) > 0 {
		return ": " + strings.TrimSpace(string(x.Stderr))
	}
	return ""
}
