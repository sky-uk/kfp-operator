package accelerators

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var configMapsResource = schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}

// dynamicConfigMapReader reads the ConfigMaps of one namespace through a dynamic client.
type dynamicConfigMapReader struct {
	client    dynamic.Interface
	namespace string
}

var _ configMapReader = dynamicConfigMapReader{}

func newConfigMapReader(client dynamic.Interface, namespace string) dynamicConfigMapReader {
	return dynamicConfigMapReader{client: client, namespace: namespace}
}

func (r dynamicConfigMapReader) Data(ctx context.Context, name string) (map[string]string, error) {
	configMap, err := r.client.Resource(configMapsResource).Namespace(r.namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get accelerators ConfigMap %q: %w", name, err)
	}
	data, _, err := unstructured.NestedStringMap(configMap.Object, "data")
	if err != nil {
		return nil, fmt.Errorf("invalid accelerators ConfigMap %q: %w", name, err)
	}
	return data, nil
}
