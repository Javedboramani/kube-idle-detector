package detector

import (
	"context"
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// IdleDeployment holds all information about an idle deployment
// Think of this like a kubectl output row with extra fields
type IdleDeployment struct {
	Name            string
	Namespace       string
	Replicas        int32
	CreatedDaysAgo  int
	ScaledZeroDays  int
	LastEventDays   int
	Confidence      string
}

func DetectIdleDeployments(clientset *kubernetes.Clientset, namespace string, idleDays int) {

	fmt.Println("\n🚀 IDLE DEPLOYMENTS")
	fmt.Println("─────────────────────────────────────────────────────────")

	// Get all deployments
	deployments, err := clientset.AppsV1().Deployments(namespace).List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		fmt.Printf("❌ Error fetching deployments: %v\n", err)
		return
	}

	var idleList []IdleDeployment
	for _, deploy := range deployments.Items {

		// Check current replicas
		replicas := int32(0)
		if deploy.Spec.Replicas != nil {
			replicas = *deploy.Spec.Replicas
		}

		// Skip deployments that have replicas running
		if replicas > 0 {
			continue
		}

		// Calculate days since created
		createdDaysAgo := int(time.Since(deploy.CreationTimestamp.Time).Hours() / 24)

		// Check ReplicaSet history to find when it was last active
		// This tells us when replicas were last scaled to 0
		scaledZeroDays := getDeploymentLastActiveDays(clientset, deploy.Namespace, deploy.Name)

		// Check events to find last activity
		lastEventDays := getLastEventDays(clientset, deploy.Namespace, deploy.Name, "Deployment")

		// Calculate confidence based on how long it has been idle
		confidence := calculateConfidence(scaledZeroDays, lastEventDays, idleDays)

		idleList = append(idleList, IdleDeployment{
			Name:           deploy.Name,
			Namespace:      deploy.Namespace,
			Replicas:       replicas,
			CreatedDaysAgo: createdDaysAgo,
			ScaledZeroDays: scaledZeroDays,
			LastEventDays:  lastEventDays,
			Confidence:     confidence,
		})
	}

	// Print results
	if len(idleList) == 0 {
		fmt.Println("  ✅ No idle deployments found!")
		return
	}

	// Print header
	fmt.Printf("  %-35s %-15s %-15s %-15s %-10s\n",
		"NAME", "NAMESPACE", "SCALED-0", "LAST-EVENT", "CONFIDENCE")
	fmt.Printf("  %-35s %-15s %-15s %-15s %-10s\n",
		"────────────────────────────────", "──────────────", "──────────────", "──────────────", "──────────")

	for _, d := range idleList {
		// Only show HIGH and MEDIUM confidence by default
		// LOW confidence means recently active — skip
		if d.Confidence == "LOW" {
			continue
		}

		scaledStr := fmt.Sprintf("%d days ago", d.ScaledZeroDays)
		eventStr := fmt.Sprintf("%d days ago", d.LastEventDays)
		if d.LastEventDays == -1 {
			eventStr = "no events"
		}

		confidenceIcon := "⚠️ "
		if d.Confidence == "HIGH" {
			confidenceIcon = "🔴"
		}

		fmt.Printf("  %-35s %-15s %-15s %-15s %s %s\n",
			d.Name,
			d.Namespace,
			scaledStr,
			eventStr,
			confidenceIcon,
			d.Confidence,
		)
	}

	fmt.Printf("\n  📊 Total idle deployments: %d\n", len(idleList))
}

// getDeploymentLastActiveDays checks ReplicaSet history
// to find when this deployment last had running replicas
func getDeploymentLastActiveDays(clientset *kubernetes.Clientset, namespace, deployName string) int {

	replicaSets, err := clientset.AppsV1().ReplicaSets(namespace).List(
		context.TODO(),
		metav1.ListOptions{},
	)
	if err != nil {
		return -1
	}

	// Find the most recent RS that belonged to this deployment
	mostRecentDays := 9999
	for _, rs := range replicaSets.Items {
		for _, owner := range rs.OwnerReferences {
			if owner.Kind == "Deployment" && owner.Name == deployName {
				days := int(time.Since(rs.CreationTimestamp.Time).Hours() / 24)
				if days < mostRecentDays {
					mostRecentDays = days
				}
			}
		}
	}

	return mostRecentDays
}

// getLastEventDays finds how many days ago the last event happened
// for a given resource — tells us when something last changed
func getLastEventDays(clientset *kubernetes.Clientset, namespace, name, kind string) int {

	events, err := clientset.CoreV1().Events(namespace).List(
		context.TODO(),
		metav1.ListOptions{
			FieldSelector: fmt.Sprintf(
				"involvedObject.name=%s,involvedObject.kind=%s",
				name, kind,
			),
		},
	)
	if err != nil || len(events.Items) == 0 {
		return -1
	}

	// Find the most recent event
	var lastTime time.Time
	for _, event := range events.Items {
		if event.LastTimestamp.Time.After(lastTime) {
			lastTime = event.LastTimestamp.Time
		}
	}

	if lastTime.IsZero() {
		return -1
	}

	return int(time.Since(lastTime).Hours() / 24)
}

// calculateConfidence scores how confident we are
// that a resource is genuinely idle and safe to investigate
func calculateConfidence(scaledZeroDays, lastEventDays, idleDays int) string {

	// If scaled to 0 very recently → LOW confidence
	if scaledZeroDays < idleDays/2 {
		return "LOW"
	}

	// If last event was recent → LOW confidence
	if lastEventDays != -1 && lastEventDays < idleDays/2 {
		return "LOW"
	}

	// If idle for longer than threshold → HIGH confidence
	if scaledZeroDays >= idleDays && (lastEventDays == -1 || lastEventDays >= idleDays) {
		return "HIGH"
	}

	// In between → MEDIUM
	return "MEDIUM"
}
