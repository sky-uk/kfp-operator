package platform

import (
	"context"
	"fmt"

	"github.com/samber/lo"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/config"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"
)

var configMapsResource = schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}

// ResolveAccelerators returns the platform with the accelerators from its
// AcceleratorsFrom added. Inline accelerators take precedence by type. On
// error it returns the zero Platform.
func ResolveAccelerators(
	ctx context.Context,
	client dynamic.Interface,
	namespace string,
	platform config.Platform,
) (config.Platform, error) {
	if platform.AcceleratorsFrom == nil {
		return platform, nil
	}
	ref := platform.AcceleratorsFrom.ConfigMapKeyRef
	optional := ptr.Deref(ref.Optional, false)

	configMap, err := client.Resource(configMapsResource).Namespace(namespace).Get(ctx, ref.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) && optional {
		return platform, nil
	}
	if err != nil {
		return config.Platform{}, fmt.Errorf("failed to get accelerators ConfigMap %q: %w", ref.Name, err)
	}
	data, _, err := unstructured.NestedStringMap(configMap.Object, "data")
	if err != nil {
		return config.Platform{}, fmt.Errorf("invalid accelerators ConfigMap %q: %w", ref.Name, err)
	}
	value, hasKey := data[ref.Key]
	if !hasKey {
		if optional {
			return platform, nil
		}
		return config.Platform{}, fmt.Errorf("accelerators ConfigMap %q has no key %q", ref.Name, ref.Key)
	}

	var accelerators config.Accelerators
	if err := yaml.UnmarshalStrict([]byte(value), &accelerators); err != nil {
		return config.Platform{}, fmt.Errorf("invalid accelerators in ConfigMap %q: %w", ref.Name, err)
	}
	if err := accelerators.Validate(); err != nil {
		return config.Platform{}, fmt.Errorf("invalid accelerators in ConfigMap %q: %w", ref.Name, err)
	}
	platform.Accelerators = lo.Assign(accelerators, platform.Accelerators)
	return platform, nil
}
