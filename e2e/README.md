# Linux E2E

Run `./e2e/run.sh` from the repository root on Linux AMD64 with Go 1.27.5+ and a local Docker Engine. The SDK reads `DOCKER_HOST`. For an active rootless Podman socket, run `DOCKER_HOST=unix://$XDG_RUNTIME_DIR/podman/podman.sock ./e2e/run.sh`. The engine must see the checkout at the same absolute path and allow NET_ADMIN inside the container.

The host builds Ancale with CGO disabled. The separate Go module in this directory uses the Docker SDK to pull missing images, then builds a Debian desktop with Headscale 0.29.9 and tailscaled 1.106.6. The first build needs Docker Hub, Debian package repositories and the Arch Linux archive. The image uses the SHA-256-verified x86_64 libghostty-vt 1.1.0 package for the SSH terminal. Subsequent runs reuse the local image tagged by the SHA-256 of the Dockerfile. Changing the Dockerfile triggers a rebuild.

The test container has networking disabled and creates a dummy interface for the two userspace nodes. It runs its own Xvfb, D-Bus, HOME and XDG directories. The scripts and application are mounted read-only. Only the timestamped evidence directory is mounted writable. Credentials and daemon state stay in a private tmpfs. The runner removes the container on exit, interruption or a five-minute test timeout. Do not invoke the inner scripts directly.

