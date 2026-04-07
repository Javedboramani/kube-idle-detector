package cmd

import (
	"fmt"
	"os"

	"github.com/iam-Javedboramani/kube-idle-detector/pkg/client"
	"github.com/iam-Javedboramani/kube-idle-detector/pkg/detector"
	"github.com/spf13/cobra"
)

// These are our CLI flags
var (
	kubeconfig    string
	kubeContext   string
	namespace     string
	allNamespaces bool
)

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Scan cluster for idle resources",
	Long:  `Scans your Kubernetes cluster and reports idle deployments, unused PVCs, and more.`,
	Run: func(cmd *cobra.Command, args []string) {

		// Step 1: Connect to cluster
		fmt.Println("🔍 Connecting to Kubernetes cluster...")
		kubeClient, err := client.Connect(kubeconfig, kubeContext)
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			os.Exit(1)
		}

		// Step 2: Determine namespace to scan
		ns := namespace
		if allNamespaces {
			ns = ""
			fmt.Println("📦 Scanning ALL namespaces...")
		} else if ns == "" {
			ns = "default"
			fmt.Printf("📦 Scanning namespace: %s\n", ns)
		} else {
			fmt.Printf("📦 Scanning namespace: %s\n", ns)
		}

		fmt.Println("─────────────────────────────────────────")

		// Step 3: Run detectors
		detector.DetectIdleDeployments(kubeClient.Clientset, ns)
		detector.DetectUnusedPVCs(kubeClient.Clientset, ns)
		detector.DetectPodsWithNoRequests(kubeClient.Clientset, ns)

		fmt.Println("─────────────────────────────────────────")
		fmt.Println("✅ Scan complete!")
	},
}

func init() {
	// Register scan command with root
	rootCmd.AddCommand(scanCmd)

	// Define CLI flags
	scanCmd.Flags().StringVar(&kubeconfig, "kubeconfig", "", "path to kubeconfig file (default: ~/.kube/config)")
	scanCmd.Flags().StringVar(&kubeContext, "context", "", "kubernetes context to use")
	scanCmd.Flags().StringVarP(&namespace, "namespace", "n", "", "namespace to scan (default: default)")
	scanCmd.Flags().BoolVarP(&allNamespaces, "all-namespaces", "A", false, "scan all namespaces")
}
