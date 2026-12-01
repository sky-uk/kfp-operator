package accelerators

import (
	"context"
	"fmt"

	"github.com/samber/lo"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/config"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/dynamic"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"
)

// configMapReader reads the data of a ConfigMap.
type configMapReader interface {
	// Data returns the data of the named ConfigMap. The error satisfies
	// apierrors.IsNotFound if the ConfigMap does not exist.
	Data(ctx context.Context, name string) (map[string]string, error)
}

// Resolve returns the platform with the accelerators from its
// AcceleratorsFrom added. Inline accelerators take precedence by type. On
// error it returns the zero Platform.
func Resolve(
	ctx context.Context,
	client dynamic.Interface,
	namespace string,
	platform config.Platform,
) (config.Platform, error) {
	return resolve(ctx, newConfigMapReader(client, namespace), platform)
}

func resolve(ctx context.Context, reader configMapReader, platform config.Platform) (config.Platform, error) {
	if platform.AcceleratorsFrom == nil {
		return platform, nil
	}
	ref := platform.AcceleratorsFrom.ConfigMapKeyRef
	optional := ptr.Deref(ref.Optional, false)

	data, err := reader.Data(ctx, ref.Name)
	if apierrors.IsNotFound(err) && optional {
		return platform, nil
	}
	if err != nil {
		return config.Platform{}, err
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
