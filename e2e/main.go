package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

func pullIfMissing(ctx context.Context, c *client.Client, ref string) error {
	_, err := c.ImageInspect(ctx, ref)
	if !errdefs.IsNotFound(err) {
		return err
	}
	fmt.Println("Pulling", ref)
	p, err := c.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return err
	}
	defer p.Close()
	return p.Wait(ctx)
}

func build(ctx context.Context, c *client.Client, tag string, data []byte) error {
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "FROM" {
			if err := pullIfMissing(ctx, c, fields[1]); err != nil {
				return err
			}
		}
	}
	var buf bytes.Buffer
	tarWriter := tar.NewWriter(&buf)
	if err := tarWriter.WriteHeader(&tar.Header{Name: "Dockerfile", Mode: 0644, Size: int64(len(data))}); err != nil {
		return err
	}
	if _, err := tarWriter.Write(data); err != nil {
		return err
	}
	if err := tarWriter.Close(); err != nil {
		return err
	}
	result, err := c.ImageBuild(ctx, &buf, client.ImageBuildOptions{Tags: []string{tag}, Remove: true, ForceRemove: true})
	if err != nil {
		return err
	}
	defer result.Body.Close()
	dec := json.NewDecoder(result.Body)
	for {
		var msg struct{ Stream, Error string }
		err := dec.Decode(&msg)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if msg.Error != "" {
			return fmt.Errorf("build: %s", msg.Error)
		}
		fmt.Print(msg.Stream)
	}
}

func run(ctx context.Context, work, out string) (err error) {
	mobyClient, err := client.New(client.FromEnv)
	if err != nil {
		return err
	}
	defer mobyClient.Close()
	data, err := os.ReadFile("Dockerfile")
	if err != nil {
		return err
	}
	tag := fmt.Sprintf("localhost/ancale-e2e:%x", sha256.Sum256(data))
	image, err := mobyClient.ImageInspect(ctx, tag)
	if errdefs.IsNotFound(err) {
		if err := build(ctx, mobyClient, tag, data); err != nil {
			return err
		}
		image, err = mobyClient.ImageInspect(ctx, tag)
	}
	if err != nil {
		return err
	}
	fmt.Println("Test image", image.ID)
	if err := os.WriteFile(filepath.Join(out, "image.txt"), []byte(tag+" "+image.ID+"\n"), 0644); err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	containerCreate, err := mobyClient.ContainerCreate(ctx, client.ContainerCreateOptions{
		Config: &container.Config{
			Image:      image.ID,
			Cmd:        []string{"bash", "e2e/inside.sh"},
			Env:        []string{"OUT=/out"},
			WorkingDir: "/test",
		},
		HostConfig: &container.HostConfig{
			NetworkMode: "none",
			CapAdd:      []string{"NET_ADMIN"},
			Tmpfs:       map[string]string{"/run": "exec,size=512m", "/tmp": "size=128m"},
			Binds:       []string{dir + ":/test/e2e:ro", work + ":/build:ro", out + ":/out:rw"},
		},
	})
	if err != nil {
		return err
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		_, removeErr := mobyClient.ContainerRemove(cleanup, containerCreate.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		err = errors.Join(err, removeErr)
	}()
	if _, err := mobyClient.ContainerStart(ctx, containerCreate.ID, client.ContainerStartOptions{}); err != nil {
		return err
	}
	wait := mobyClient.ContainerWait(ctx, containerCreate.ID, client.ContainerWaitOptions{})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-wait.Error:
		return err
	case status := <-wait.Result:
		logs, err := mobyClient.ContainerLogs(ctx, containerCreate.ID, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
		if err != nil {
			return err
		}
		defer logs.Close()
		file, err := os.Create(filepath.Join(out, "container.log"))
		if err != nil {
			return err
		}
		defer file.Close()
		if _, err := stdcopy.StdCopy(io.MultiWriter(os.Stdout, file), io.MultiWriter(os.Stderr, file), logs); err != nil {
			return err
		}
		if status.Error != nil {
			return errors.New(status.Error.Message)
		}
		if status.StatusCode != 0 {
			return fmt.Errorf("test container exited with status %d", status.StatusCode)
		}
		return nil
	}
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("use ./e2e/run.sh")
	}
	out, err := filepath.Abs("../artifacts/e2e/" + time.Now().Format("20060102-150405.000000"))
	if err != nil {
		log.Fatal(err)
	}
	if err := os.Mkdir(out, 0755); err != nil {
		log.Fatal(err)
	}
	fmt.Println(out)
	if err := os.WriteFile(filepath.Join(out, "reproduce.txt"), []byte("./e2e/run.sh\n"), 0644); err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1], out); err != nil {
		log.Fatal(err)
	}
}
