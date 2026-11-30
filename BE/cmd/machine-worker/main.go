package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/kuayle/kuayle-backend/internal/machine"
	"github.com/kuayle/kuayle-backend/internal/worker"
)

func main() {
	url := flag.String("url", "", "Kuayle worker control HTTPS URL")
	state := flag.String("state", "/var/lib/kuayle-worker", "persistent identity and journal directory")
	socket := flag.String("socket", "/var/run/docker.sock", "local Docker socket path")
	quota := flag.String("quota", "hard", "hard or monitored")
	disk := flag.String("data-root", "/var/lib/docker", "local Docker data filesystem for disk telemetry")
	flag.Parse()
	if *quota != "hard" && *quota != "monitored" {
		log.Fatal("unknown quota mode")
	}
	rt, err := machine.NewDockerRuntime(machine.DockerConfig{Worker: true, Host: "unix://" + *socket, DiskQuotaMode: *quota, HostDiskPath: *disk, HostDiskMinFreePercent: 5, HostDiskMinFreeGB: 5, ComposeImages: []string{"docker.io/library"}})
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	client := worker.Client{URL: *url, Dir: *state, QuotaMode: *quota, Docker: rt}
	if err := client.Run(ctx, os.Stdin); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
