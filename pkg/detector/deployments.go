package detector

import (
	"context"
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// DetectIdleDeployments finds deployments with 0 replicas
func DetectIdleDeployments(clientset *kubernetes.Clientset, namespace string) {

	fmt.Println("\n🚀 IDLE DEPLOYMENTS (0 replicas)")
	fmt.Println("─────────────────────────────────────────")

	// Get all deployments in the namespace
	// This is like running: kubectl get deployments -n <namespace>
	deployments, err := clientset.AppsV1().Deployments(namespace).List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		fmt.Printf("❌ Error fetching deployments: %v\n", err)
		return
	}

	// Counter to track how many idle ones we find
	idleCount := 0

	// Loop through every deployment
	// This is like checking each row of: kubectl get deployments
	for _, deploy := range deployments.Items {

		// Check if replicas is 0 or not set
		replicas := int32(0)
		if deploy.Spec.Replicas != nil {
			replicas = *deploy.Spec.Replicas
		}

		if replicas == 0 {
			// Calculate how long it has been idle
			age := time.Since(deploy.CreationTimestamp.Time)
			days := int(age.Hours() / 24)

			fmt.Printf("  ⚠️  %-40s | Replicas: 0 | Age: %d days | Namespace: %s\n",
				deploy.Name,
				days,
				deploy.Namespace,
			)
			idleCount++
		}
	}

	if idleCount == 0 {
		fmt.Println("  ✅ No idle deployments found!")
	} else {
		fmt.Printf("\n  📊 Total idle deployments found: %d\n", idleCount)
	}
}
