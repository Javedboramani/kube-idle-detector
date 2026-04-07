package client

import (
	"fmt"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// KubeClient holds our connection to the cluster
type KubeClient struct {
	Clientset *kubernetes.Clientset
}

// Connect builds a Kubernetes client from kubeconfig
// Works for: local kubeconfig, GKE, EKS, AKS, in-cluster
func Connect(kubeconfig string, context string) (*KubeClient, error) {

	// Step 1: Setup kubeconfig loading rules
	// This looks for kubeconfig in:
	// 1. --kubeconfig flag value
	// 2. KUBECONFIG environment variable
	// 3. ~/.kube/config (default)
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfig != "" {
		loadingRules.ExplicitPath = kubeconfig
	}

	// Step 2: Allow switching between contexts
	// context = which cluster to connect to
	configOverrides := &clientcmd.ConfigOverrides{}
	if context != "" {
		configOverrides.CurrentContext = context
	}

	// Step 3: Build the config
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		configOverrides,
	).ClientConfig()

	// Step 4: If kubeconfig fails, try in-cluster config
	// This works when tool runs as a pod INSIDE the cluster
	if err != nil {
		fmt.Println("kubeconfig not found, trying in-cluster config...")
		config, err = rest.InClusterConfig()
		if err != nil {
			return nil, fmt.Errorf("cannot connect to cluster: %v", err)
		}
	}

	// Step 5: Create the clientset (our main API object)
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("error creating kubernetes client: %v", err)
	}

	fmt.Println("✅ Successfully connected to cluster!")
	return &KubeClient{Clientset: clientset}, nil
}
