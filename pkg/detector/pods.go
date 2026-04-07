package detector

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// DetectPodsWithNoRequests finds pods that have no CPU/memory requests set
// These are dangerous — they can consume unlimited resources
func DetectPodsWithNoRequests(clientset *kubernetes.Clientset, namespace string) {

	fmt.Println("\n⚡ PODS WITH NO RESOURCE REQUESTS")
	fmt.Println("─────────────────────────────────────────")

	// Get all pods
	// Like: kubectl get pods -n <namespace>
	pods, err := clientset.CoreV1().Pods(namespace).List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		fmt.Printf("❌ Error fetching pods: %v\n", err)
		return
	}

	noRequestCount := 0

	for _, pod := range pods.Items {

		// Skip pods that are not running
		// No point flagging already dead pods
		if pod.Status.Phase != "Running" {
			continue
		}

		// Check every container in the pod
		for _, container := range pod.Spec.Containers {
			cpuRequest := container.Resources.Requests.Cpu()
			memRequest := container.Resources.Requests.Memory()

			// If CPU or memory request is zero/not set — flag it
			if cpuRequest.IsZero() || memRequest.IsZero() {
				fmt.Printf("  ⚠️  Pod: %-35s | Container: %-25s | Namespace: %s\n",
					pod.Name,
					container.Name,
					pod.Namespace,
				)
				noRequestCount++
				break // one warning per pod is enough
			}
		}
	}

	if noRequestCount == 0 {
		fmt.Println("  ✅ All running pods have resource requests set!")
	} else {
		fmt.Printf("\n  📊 Total pods with no resource requests: %d\n", noRequestCount)
	}
}
