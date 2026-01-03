package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/csmith/envflag"
)

var (
	envVarName   = flag.String("envVarName", "TAILSCALE_AUTH_KEY", "Env var to set with the auth key")
	clientID     = flag.String("client-id", "", "Tailscale OAuth client ID")
	clientSecret = flag.String("client-secret", "", "Tailscale OAuth client secret")
	tag          = flag.String("tag", "", "Tailscale tag for the ephemeral node")
)

func main() {
	flag.Usage = func() {
		_, _ = fmt.Fprintf(flag.CommandLine.Output(), "Wraps a command, obtaining and settings an appropriate "+
			"environmental variable to provide ephemeral tailscale auth key\n\n")
		_, _ = fmt.Fprintf(flag.CommandLine.Output(), "Usage of %s: <wrapped command>\n", os.Args[0])
		flag.PrintDefaults()
	}
	args := flag.Args()
	envflag.Parse(envflag.WithPrefix("TSWRAPPER_"))
	if *clientID == "" || *clientSecret == "" || *tag == "" || len(args) == 0 {
		flag.Usage()
		os.Exit(1)
	}
	authKey, err := GetAuthKey(*clientID, *clientSecret, *tag)
	if err != nil {
		slog.Error("Failed to get auth key", "error", err)
		os.Exit(1)
	}
	err = os.Setenv(*envVarName, authKey)
	if err != nil {
		slog.Error("Unable to set env var", "error", err)
		os.Exit(1)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout

	if err = cmd.Start(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Failed to run application: %v\n", err)
		os.Exit(1)
	}

	go wait(cmd)
	proxySignals(cmd)
}

func proxySignals(cmd *exec.Cmd) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGUSR1, syscall.SIGUSR2)

	for {
		sig := <-signals
		if err := cmd.Process.Signal(sig); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "Failed to signal child process: %v\n", err)
			os.Exit(2)
		}
	}
}

func wait(cmd *exec.Cmd) {
	if err := cmd.Wait(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Application failed: %v\n", err)
		os.Exit(3)
	}

	os.Exit(0)
}
