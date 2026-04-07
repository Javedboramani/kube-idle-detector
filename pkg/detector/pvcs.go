package detector

import (
	"context"
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// DetectUnusedPVCs finds PersistentVolumeClaims that are not bound to any pod
func DetectUnusedPVCs(clientset *kubernetes.Clientset, namespace string) {

	fmt.Println("\n💾 UNUSED PVCs (not mounted by any pod)")
	fmt.Println("─────────────────────────────────────────")

	// Get all PVCs
	// Like: kubectl get pvc -n <namespace>
	pvcs, err := clientset.CoreV1().PersistentVolumeClaims(namespace).List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		fmt.Printf("❌ Error fetching PVCs: %v\n", err)
		return
	}

	// Get all pods to check which PVCs are actually used
	// Like: kubectl get pods -n <namespace>
	pods, err := clientset.CoreV1().Pods(namespace).List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		fmt.Printf("❌ Error fetching pods: %v\n", err)
		return
	}

	// Build a set of PVC names that ARE being used by pods
	// Think of this as a checklist of "in use" PVCs
	usedPVCs := make(map[string]bool)
	for _, pod := range pods.Items {
		for _, volume := range pod.Spec.Volumes {
			if volume.PersistentVolumeClaim != nil {
				usedPVCs[volume.PersistentVolumeClaim.ClaimName] = true
			}
		}
	}

	// Now check each PVC — if not in our "used" list, it is idle
	unusedCount := 0
	for _, pvc := range pvcs.Items {
		if !usedPVCs[pvc.Name] {
			age := time.Since(pvc.CreationTimestamp.Time)
			days := int(age.Hours() / 24)

			// Get storage size
			storage := pvc.Spec.Resources.Requests.Storage()
			size := "unknown"
			if storage != nil {
				size = storage.String()
			}

			fmt.Printf("  ⚠️  %-40s | Size: %-6s | Age: %d days | Namespace: %s\n",
				pvc.Name,
				size,
				days,
				pvc.Namespace,
			)
			unusedCount++
		}
	}

	if unusedCount == 0 {
		fmt.Println("  ✅ No unused PVCs found!")
	} else {
		fmt.Printf("\n  📊 Total unused PVCs found: %d\n", unusedCount)
	}
}
