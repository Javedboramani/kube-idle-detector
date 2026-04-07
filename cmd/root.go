package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "kube-idle-detector",
	Short: "Detect idle and wasted resources in Kubernetes clusters",
	Long: `
kube-idle-detector scans your Kubernetes cluster and identifies
idle deployments, unused PVCs, and pods wasting resources.
Helps you save cost by finding what can be cleaned up.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
