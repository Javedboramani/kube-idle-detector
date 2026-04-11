package cmd

import (
	"fmt"
	"os"

	"github.com/iam-Javedboramani/kube-idle-detector/pkg/client"
	"github.com/iam-Javedboramani/kube-idle-detector/pkg/detector"
	"github.com/spf13/cobra"
)

// All CLI flags stored as variables
var (
	// Connection flags
	kubeconfig  string
	kubeContext string

	// Scope flags
	namespace     string
	allNamespaces bool

	// Detector flags — which checks to run
	checkIdleDeployments  bool
	checkStorage          bool
	checkOrphanedPVs      bool
	checkNoRequests       bool
	checkAll              bool

	// Threshold flags
	idleDays int

	// Cost flags
	showCost      bool
	cloudProvider string

	// Output flags
	outputFormat string
	exportPath   string
)

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Scan cluster for idle and wasteful resources",
	Long: `
Scans your Kubernetes cluster and reports:
  - Idle deployments (0 replicas for N days)
  - Orphaned PVs (PVC deleted but PV still exists)
  - Unused storage (PV+PVC exist but no pod using them)
  - Pods with no resource requests set

Examples:
  # Scan everything in all namespaces
  kube-idle-detector scan --all-namespaces

  # Scan only idle deployments
  kube-idle-detector scan --all-namespaces --idle-deployments

  # Scan storage with cost estimate
  kube-idle-detector scan --storage --show-cost --cloud gcp

  # Scan with custom idle threshold
  kube-idle-detector scan --all-namespaces --idle-days 14

  # Export results to JSON
  kube-idle-detector scan --all-namespaces --output json`,

	Run: func(cmd *cobra.Command, args []string) {

		// Step 1: Connect to cluster
		fmt.Println("🔍 Connecting to Kubernetes cluster...")
		kubeClient, err := client.Connect(kubeconfig, kubeContext)
		if err != nil {
			fmt.Printf("❌ Error connecting to cluster: %v\n", err)
			os.Exit(1)
		}

		// Step 2: Determine namespace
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

		// Step 3: Determine which checks to run
		// If no specific flag given → run everything
		runAll := checkAll || (!checkIdleDeployments && !checkStorage && !checkOrphanedPVs && !checkNoRequests)

		fmt.Printf("⏱️  Idle threshold: %d days\n", idleDays)
		fmt.Println("─────────────────────────────────────────────────────────")

		// Step 4: Run selected detectors
		if runAll || checkIdleDeployments {
			detector.DetectIdleDeployments(kubeClient.Clientset, ns, idleDays)
		}

		if runAll || checkStorage || checkOrphanedPVs {
			detector.DetectStorageWaste(kubeClient.Clientset, ns, idleDays, showCost, cloudProvider)
		}

		if runAll || checkNoRequests {
			detector.DetectPodsWithNoRequests(kubeClient.Clientset, ns)
		}

		fmt.Println("─────────────────────────────────────────────────────────")
		fmt.Println("✅ Scan complete!")

		// Step 5: Export if requested
		if exportPath != "" {
			fmt.Printf("📄 Exporting report to: %s\n", exportPath)
			// We will add this in reporter phase
		}
	},
}

func init() {
	rootCmd.AddCommand(scanCmd)

	// Connection flags
	scanCmd.Flags().StringVar(&kubeconfig, "kubeconfig", "", "path to kubeconfig file (default: ~/.kube/config)")
	scanCmd.Flags().StringVar(&kubeContext, "context", "", "kubernetes context to use")

	// Scope flags
	scanCmd.Flags().StringVarP(&namespace, "namespace", "n", "", "namespace to scan (default: default)")
	scanCmd.Flags().BoolVarP(&allNamespaces, "all-namespaces", "A", false, "scan all namespaces")

	// Detector flags
	scanCmd.Flags().BoolVar(&checkIdleDeployments, "idle-deployments", false, "scan for idle deployments with 0 replicas")
	scanCmd.Flags().BoolVar(&checkStorage, "storage", false, "scan PV and PVC storage waste")
	scanCmd.Flags().BoolVar(&checkOrphanedPVs, "orphaned-pvs", false, "scan for orphaned PVs where PVC was deleted")
	scanCmd.Flags().BoolVar(&checkNoRequests, "no-resource-requests", false, "scan pods with no CPU/memory requests")
	scanCmd.Flags().BoolVar(&checkAll, "all-checks", false, "run all checks (default behavior)")

	// Threshold flags
	scanCmd.Flags().IntVar(&idleDays, "idle-days", 30, "number of days before resource is considered idle")

	// Cost flags
	scanCmd.Flags().BoolVar(&showCost, "show-cost", false, "show estimated monthly cost of wasted resources")
	scanCmd.Flags().StringVar(&cloudProvider, "cloud", "gcp", "cloud provider for cost estimates: gcp, aws, azure")

	// Output flags
	scanCmd.Flags().StringVarP(&outputFormat, "output", "o", "table", "output format: table, json, csv")
	scanCmd.Flags().StringVar(&exportPath, "export", "", "export report to file path")
}
