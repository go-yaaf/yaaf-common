package utils

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	dockerMutationTimeout = 60 * time.Second
	dockerQueryTimeout    = 15 * time.Second
)

var validContainerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func validateContainerName(name string) error {
	if !validContainerName.MatchString(name) {
		return fmt.Errorf("invalid container name: %q", name)
	}
	return nil
}

// region Docker configuration object ----------------------------------------------------------------------------------

// DockerContainer provides a fluent API for configuring and managing a Docker container.
// It simplifies the process of building and executing `docker` commands.
type DockerContainer struct {
	image      string            // The Docker image to use for the container.
	name       string            // The name to assign to the container.
	ports      map[string]string // A map of port mappings from host to container (e.g., "8080:80").
	vars       map[string]string // A map of environment variables to set in the container.
	labels     map[string]string // A map of labels to apply to the container.
	entryPoint []string          // The entrypoint command and arguments for the container.
	autoRemove bool              // If true, the container will be automatically removed on exit.
}

// Name sets the name of the container.
func (c *DockerContainer) Name(value string) *DockerContainer {
	c.name = value
	return c
}

// Port adds a single port mapping to the container configuration.
func (c *DockerContainer) Port(external, internal string) *DockerContainer {
	if c.ports == nil {
		c.ports = make(map[string]string)
	}
	c.ports[external] = internal
	return c
}

// Ports adds multiple port mappings to the container configuration.
func (c *DockerContainer) Ports(ports map[string]string) *DockerContainer {
	if c.ports == nil {
		c.ports = make(map[string]string, len(ports))
	}
	for k, v := range ports {
		c.ports[k] = v
	}
	return c
}

// Var adds a single environment variable to the container configuration.
func (c *DockerContainer) Var(key, value string) *DockerContainer {
	if c.vars == nil {
		c.vars = make(map[string]string)
	}
	c.vars[key] = value
	return c
}

// Vars adds multiple environment variables to the container configuration.
func (c *DockerContainer) Vars(vars map[string]string) *DockerContainer {
	if c.vars == nil {
		c.vars = make(map[string]string, len(vars))
	}
	for k, v := range vars {
		c.vars[k] = v
	}
	return c
}

// Label adds a single label to the container configuration.
func (c *DockerContainer) Label(label, value string) *DockerContainer {
	if c.labels == nil {
		c.labels = make(map[string]string)
	}
	c.labels[label] = value
	return c
}

// Labels adds multiple labels to the container configuration.
func (c *DockerContainer) Labels(labels map[string]string) *DockerContainer {
	if c.labels == nil {
		c.labels = make(map[string]string, len(labels))
	}
	for k, v := range labels {
		c.labels[k] = v
	}
	return c
}

// EntryPoint sets the entrypoint for the container.
func (c *DockerContainer) EntryPoint(args ...string) *DockerContainer {
	c.entryPoint = args
	return c
}

// AutoRemove sets whether the container should be automatically removed when it stops.
func (c *DockerContainer) AutoRemove(value bool) *DockerContainer {
	c.autoRemove = value
	return c
}

// Run executes the `docker run` command based on the configured container settings.
// If the container is already running, it does nothing.
func (c *DockerContainer) Run() error {
	if c.name != "" {
		if err := validateContainerName(c.name); err != nil {
			return err
		}
	}
	if c.IsRunning() {
		return nil
	}

	args := make([]string, 0, 8+2*len(c.ports)+2*len(c.vars)+2*len(c.labels)+len(c.entryPoint))
	args = append(args, "run", "-d") // Run in detached mode.

	if c.autoRemove {
		args = append(args, "--rm")
	}
	if c.name != "" {
		args = append(args, "--name", c.name)
	}

	for ext, in := range c.ports {
		args = append(args, "-p", fmt.Sprintf("%s:%s", ext, in))
	}

	if len(c.ports) == 0 {
		args = append(args, "-h", getMachineIP())
	}

	for k, v := range c.vars {
		args = append(args, "-e", fmt.Sprintf("%s=%s", k, v))
	}

	for k, v := range c.labels {
		args = append(args, "-l", fmt.Sprintf("%s=%s", k, v))
	}

	if c.image == "" {
		return fmt.Errorf("docker image is not specified")
	}
	args = append(args, c.image)
	args = append(args, c.entryPoint...)

	ctx, cancel := context.WithTimeout(context.Background(), dockerMutationTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to run container: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

// Stop stops and removes the container.
func (c *DockerContainer) Stop() error {
	if c.name == "" {
		return fmt.Errorf("container name is not specified")
	}
	if err := validateContainerName(c.name); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), dockerMutationTimeout)
	defer cancel()

	// Stop the container.
	stopCmd := exec.CommandContext(ctx, "docker", "stop", c.name)
	if out, err := stopCmd.CombinedOutput(); err != nil {
		// Ignore "No such container" errors, as the container might already be stopped.
		if !strings.Contains(string(out), "No such container") && !strings.Contains(err.Error(), "No such container") {
			return fmt.Errorf("failed to stop container %s: %s: %w", c.name, strings.TrimSpace(string(out)), err)
		}
	}

	// If auto-remove is not enabled, manually remove the container.
	if !c.autoRemove {
		rmCmd := exec.CommandContext(ctx, "docker", "rm", c.name)
		if out, err := rmCmd.CombinedOutput(); err != nil {
			if !strings.Contains(string(out), "No such container") && !strings.Contains(err.Error(), "No such container") {
				return fmt.Errorf("failed to remove container %s: %s: %w", c.name, strings.TrimSpace(string(out)), err)
			}
		}
	}
	return nil
}

// Exists checks if a container with the configured name exists (either running or stopped).
func (c *DockerContainer) Exists() bool {
	if c.name == "" || validateContainerName(c.name) != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), dockerQueryTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "ps", "-a", "--filter", fmt.Sprintf("name=%s", c.name))
	out, err := cmd.Output()
	return err == nil && strings.Contains(string(out), c.name)
}

// IsRunning checks if a container with the configured name is currently running.
func (c *DockerContainer) IsRunning() bool {
	if c.name == "" || validateContainerName(c.name) != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), dockerQueryTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "ps", "--filter", fmt.Sprintf("name=%s", c.name), "--filter", "status=running")
	out, err := cmd.Output()
	return err == nil && strings.Contains(string(out), c.name)
}

// endregion

// region Singleton Pattern --------------------------------------------------------------------------------------------

// dockerUtils is a singleton struct providing Docker utility functions.
type dockerUtils struct{}

var (
	dockerUtilsSingleton *dockerUtils
	once                 sync.Once
)

// DockerUtils returns a singleton instance of the dockerUtils.
// This utility uses shell commands to interact with Docker, avoiding direct dependency on the Docker client library.
func DockerUtils() *dockerUtils {
	once.Do(func() {
		dockerUtilsSingleton = &dockerUtils{}
	})
	return dockerUtilsSingleton
}

// endregion

// region Docker utilities ---------------------------------------------------------------------------------------------

// CreateContainer creates a new DockerContainer configuration with the specified image.
func (c *dockerUtils) CreateContainer(image string) *DockerContainer {
	return &DockerContainer{
		image:      image,
		ports:      make(map[string]string),
		vars:       make(map[string]string),
		labels:     make(map[string]string),
		autoRemove: true,
	}
}

// StopContainer stops and removes a container by its name.
func (c *dockerUtils) StopContainer(containerName string) error {
	if containerName == "" {
		return fmt.Errorf("container name is required")
	}
	if err := validateContainerName(containerName); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), dockerMutationTimeout)
	defer cancel()

	// Stop the container.
	stopCmd := exec.CommandContext(ctx, "docker", "stop", containerName)
	_ = stopCmd.Run() // Ignore error, as container might not be running.

	// Remove the container.
	rmCmd := exec.CommandContext(ctx, "docker", "rm", containerName)
	_ = rmCmd.Run() // Ignore error, as container might already be removed.

	return nil
}

// ContainerExists checks if a container with the given name exists.
func (c *dockerUtils) ContainerExists(containerName string) bool {
	if containerName == "" || validateContainerName(containerName) != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), dockerQueryTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "ps", "-a", "--filter", fmt.Sprintf("name=%s", containerName))
	out, err := cmd.Output()
	return err == nil && strings.Contains(string(out), containerName)
}

// endregion

// region PRIVATE SECTION ----------------------------------------------------------------------------------------------

// getMachineIP returns a non-localhost IPv4 address of the machine.
func getMachineIP() string {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}

	for _, addr := range addresses {
		if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
			if ipNet.IP.To4() != nil {
				return ipNet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}

// endregion
