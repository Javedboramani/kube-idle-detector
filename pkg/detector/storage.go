package detector

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// StorageWaste holds full picture of a wasteful storage resource
type StorageWaste struct {
	PVName        string
	PVCName       string
	Namespace     string
	SizeGB        int64
	Status        string // ORPHANED, UNUSED, ABANDONED, UNBOUND
	LastUsedDays  int
	StorageClass  string
	Confidence    string
	MonthlyCost   float64
}

// Cloud provider pricing per GB per month
var storagePricing = map[string]map[string]float64{
	"gcp": {
		"standard": 0.04,
		"ssd":      0.17,
		"default":  0.04,
	},
	"aws": {
		"gp2":     0.10,
		"gp3":     0.08,
		"default": 0.10,
	},
	"azure": {
		"standard": 0.05,
		"premium":  0.15,
		"default":  0.05,
	},
}

func DetectStorageWaste(clientset *kubernetes.Clientset, namespace string, idleDays int, showCost bool, cloud string) {

	fmt.Println("\n💾 STORAGE WASTE ANALYSIS (PV + PVC)")
	fmt.Println("─────────────────────────────────────────────────────────")

	// Step 1: Get ALL PVs (cluster-wide, PVs are not namespaced)
	pvs, err := clientset.CoreV1().PersistentVolumes().List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		fmt.Printf("❌ Error fetching PVs: %v\n", err)
		return
	}

	// Step 2: Get all PVCs in namespace
	pvcs, err := clientset.CoreV1().PersistentVolumeClaims(namespace).List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		fmt.Printf("❌ Error fetching PVCs: %v\n", err)
		return
	}

	// Step 3: Get all pods to check what is actually mounted
	pods, err := clientset.CoreV1().Pods(namespace).List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		fmt.Printf("❌ Error fetching pods: %v\n", err)
		return
	}

	// Step 4: Build a map of PVCs currently mounted by pods
	// key = PVC name, value = pod name using it
	mountedPVCs := make(map[string]string)
	for _, pod := range pods.Items {
		for _, volume := range pod.Spec.Volumes {
			if volume.PersistentVolumeClaim != nil {
				mountedPVCs[volume.PersistentVolumeClaim.ClaimName] = pod.Name
			}
		}
	}

	// Step 5: Build a map of PVC names that exist
	// key = PVC name, value = PVC object
	existingPVCs := make(map[string]corev1.PersistentVolumeClaim)
	for _, pvc := range pvcs.Items {
		existingPVCs[pvc.Name] = pvc
	}

	// Step 6: Analyze each PV and classify it
	var wasteList []StorageWaste
	for _, pv := range pvs.Items {

		waste := analyzeStorageWaste(
			pv,
			existingPVCs,
			mountedPVCs,
			clientset,
			namespace,
			idleDays,
			cloud,
		)

		// nil means this PV is actively in use — skip it
		if waste != nil {
			wasteList = append(wasteList, *waste)
		}
	}

	// Step 7: Print results
	if len(wasteList) == 0 {
		fmt.Println("  ✅ No storage waste found!")
		return
	}

	// Print table header
	fmt.Printf("  %-30s %-25s %-8s %-12s %-12s %-10s\n",
		"PV NAME", "PVC NAME", "SIZE", "STATUS", "LAST USED", "CONFIDENCE")
	fmt.Printf("  %-30s %-25s %-8s %-12s %-12s %-10s\n",
		"──────────────────────────────",
		"────────────────────────",
		"───────",
		"───────────",
		"───────────",
		"──────────")

	var totalWastedGB int64
	var totalMonthlyCost float64

	for _, w := range wasteList {

		// Status icon
		icon := "⚠️ "
		if w.Status == "ORPHANED" || w.Status == "UNBOUND" {
			icon = "🔴"
		}

		lastUsedStr := fmt.Sprintf("%d days ago", w.LastUsedDays)
		if w.LastUsedDays == -1 {
			lastUsedStr = "never/unknown"
		}

		fmt.Printf("  %-30s %-25s %-8s %-12s %-12s %s %-8s\n",
			truncate(w.PVName, 30),
			truncate(w.PVCName, 25),
			fmt.Sprintf("%dGi", w.SizeGB),
			w.Status,
			lastUsedStr,
			icon,
			w.Confidence,
		)

		totalWastedGB += w.SizeGB
		totalMonthlyCost += w.MonthlyCost
	}

	// Step 8: Show cost summary if requested
	fmt.Printf("\n  📊 Total wasteful storage resources: %d\n", len(wasteList))
	fmt.Printf("  📊 Total wasted storage: %dGi\n", totalWastedGB)

	if showCost {
		fmt.Println("\n  💰 ESTIMATED MONTHLY COST OF WASTE")
		fmt.Println("  ─────────────────────────────────")

		for _, w := range wasteList {
			if w.MonthlyCost > 0 {
				fmt.Printf("  %-30s %dGi  →  $%.2f/month\n",
					truncate(w.PVName, 30),
					w.SizeGB,
					w.MonthlyCost,
				)
			}
		}

		fmt.Printf("\n  💸 TOTAL MONTHLY WASTE:  $%.2f\n", totalMonthlyCost)
		fmt.Printf("  💸 TOTAL ANNUAL WASTE:   $%.2f\n", totalMonthlyCost*12)
	}
}

// analyzeStorageWaste takes one PV and figures out its waste status
// Returns nil if PV is actively in use
func analyzeStorageWaste(
	pv corev1.PersistentVolume,
	existingPVCs map[string]corev1.PersistentVolumeClaim,
	mountedPVCs map[string]string,
	clientset *kubernetes.Clientset,
	namespace string,
	idleDays int,
	cloud string,
) *StorageWaste {

	// Get PV size in GB
	sizeGB := int64(0)
	if storage, ok := pv.Spec.Capacity[corev1.ResourceStorage]; ok {
		sizeGB = storage.Value() / (1024 * 1024 * 1024)
	}

	// Get storage class for cost calculation
	storageClass := pv.Spec.StorageClassName
	if storageClass == "" {
		storageClass = "default"
	}

	// Calculate monthly cost
	monthlyCost := calculateStorageCost(sizeGB, storageClass, cloud)

	pvcName := "[NO PVC]"
	pvcNamespace := namespace

	// Get PVC reference if exists
	if pv.Spec.ClaimRef != nil {
		pvcName = pv.Spec.ClaimRef.Name
		pvcNamespace = pv.Spec.ClaimRef.Namespace
	}

	// CASE 1: PV is Available — never claimed by any PVC
	if pv.Status.Phase == corev1.VolumeAvailable {
		return &StorageWaste{
			PVName:       pv.Name,
			PVCName:      "[NEVER CLAIMED]",
			Namespace:    pvcNamespace,
			SizeGB:       sizeGB,
			Status:       "UNBOUND",
			LastUsedDays: -1,
			StorageClass: storageClass,
			Confidence:   "HIGH",
			MonthlyCost:  monthlyCost,
		}
	}

	// CASE 2: PV is Released — PVC was deleted but PV still exists
	// This is the most expensive leak!
	if pv.Status.Phase == corev1.VolumeReleased {
		lastUsedDays := int(time.Since(pv.CreationTimestamp.Time).Hours() / 24)
		return &StorageWaste{
			PVName:       pv.Name,
			PVCName:      pvcName + " [DELETED]",
			Namespace:    pvcNamespace,
			SizeGB:       sizeGB,
			Status:       "ORPHANED",
			LastUsedDays: lastUsedDays,
			StorageClass: storageClass,
			Confidence:   "HIGH",
			MonthlyCost:  monthlyCost,
		}
	}

	// CASE 3: PV is Bound — check if PVC is actually being used
	if pv.Status.Phase == corev1.VolumeBound && pv.Spec.ClaimRef != nil {

		pvc, pvcExists := existingPVCs[pv.Spec.ClaimRef.Name]
		if !pvcExists {
			// PVC not in our namespace scope — skip
			return nil
		}

		// Check if any pod is mounting this PVC
		_, isMounted := mountedPVCs[pvc.Name]
		if isMounted {
			// Actively in use — not waste
			return nil
		}

		// PVC exists but no pod is using it
		// Check how long since last used via events
		lastEventDays := getLastEventDays(clientset, pvcNamespace, pvc.Name, "PersistentVolumeClaim")
		confidence := calculateConfidence(lastEventDays, lastEventDays, idleDays)

		status := "UNUSED"
		if lastEventDays > idleDays {
			status = "ABANDONED"
		}

		return &StorageWaste{
			PVName:       pv.Name,
			PVCName:      pvc.Name,
			Namespace:    pvcNamespace,
			SizeGB:       sizeGB,
			Status:       status,
			LastUsedDays: lastEventDays,
			StorageClass: storageClass,
			Confidence:   confidence,
			MonthlyCost:  monthlyCost,
		}
	}

	return nil
}

// calculateStorageCost estimates monthly cost based on size and cloud
func calculateStorageCost(sizeGB int64, storageClass, cloud string) float64 {
	pricing, cloudExists := storagePricing[cloud]
	if !cloudExists {
		pricing = storagePricing["gcp"]
	}

	// Try to match storage class to pricing tier
	costPerGB, exists := pricing[storageClass]
	if !exists {
		costPerGB = pricing["default"]
	}

	return float64(sizeGB) * costPerGB
}

// truncate shortens a string to maxLen for clean table output
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
