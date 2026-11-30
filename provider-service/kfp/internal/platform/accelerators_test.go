//go:build unit

package platform

import (
	"context"

	"github.com/kubeflow/pipelines/kubernetes_platform/go/kubernetesplatform"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/config"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

var _ = Describe("ResolveAccelerators", func() {
	const namespace = "kfp-operator"
	t4 := config.Accelerator{ResourceType: "nvidia.com/gpu", NodeSelector: map[string]string{"nvidia.com/gpu-type": "t4"}}
	inlineT4 := config.Accelerator{ResourceType: "example.com/gpu"}

	configMap := func(data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "accelerators", Namespace: namespace}, Data: data}
	}
	platformFrom := func(key string, optional bool, inline config.Accelerators) config.Platform {
		ref := &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "accelerators"}, Key: key, Optional: &optional}
		return config.Platform{Accelerators: inline, AcceleratorsFrom: &config.AcceleratorsSource{ConfigMapKeyRef: ref}}
	}
	resolve := func(platform config.Platform, objects ...runtime.Object) (config.Platform, error) {
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		return ResolveAccelerators(context.Background(), dynamicfake.NewSimpleDynamicClient(scheme, objects...), namespace, platform)
	}
	acceleratorsYAML := map[string]string{"accelerators.yaml": "nvidia-t4:\n  resourceType: nvidia.com/gpu\n  nodeSelector:\n    nvidia.com/gpu-type: t4\nnvidia-l4:\n  resourceType: nvidia.com/gpu\n"}

	It("returns the platform unchanged without acceleratorsFrom", func() {
		platform := config.Platform{Accelerators: config.Accelerators{"nvidia-l4": inlineT4}}

		resolved, err := resolve(platform, configMap(acceleratorsYAML))

		Expect(err).ToNot(HaveOccurred())
		Expect(resolved).To(Equal(platform))
	})

	It("adds the ConfigMap's accelerators, which inline accelerators override", func() {
		platform := platformFrom("accelerators.yaml", false, config.Accelerators{"nvidia-l4": inlineT4})

		resolved, err := resolve(platform, configMap(acceleratorsYAML))

		Expect(err).ToNot(HaveOccurred())
		Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": inlineT4}))
	})

	It("keeps the other platform settings", func() {
		platform := platformFrom("accelerators.yaml", false, nil)
		platform.Kubernetes = &kubernetesplatform.KubernetesExecutorConfig{
			NodeSelector: &kubernetesplatform.NodeSelector{Labels: map[string]string{"pool": "ml"}},
		}

		resolved, err := resolve(platform, configMap(acceleratorsYAML))

		Expect(err).ToNot(HaveOccurred())
		Expect(resolved.Kubernetes).To(BeIdenticalTo(platform.Kubernetes))
		Expect(resolved.AcceleratorsFrom).To(BeIdenticalTo(platform.AcceleratorsFrom))
	})

	It("does not modify the platform it is given", func() {
		platform := platformFrom("accelerators.yaml", false, config.Accelerators{"nvidia-l4": inlineT4})

		_, err := resolve(platform, configMap(acceleratorsYAML))

		Expect(err).ToNot(HaveOccurred())
		Expect(platform.Accelerators).To(Equal(config.Accelerators{"nvidia-l4": inlineT4}))
	})

	It("keeps the inline accelerators when an optional ConfigMap is missing", func() {
		platform := platformFrom("accelerators.yaml", true, config.Accelerators{"nvidia-l4": inlineT4})

		resolved, err := resolve(platform)

		Expect(err).ToNot(HaveOccurred())
		Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-l4": inlineT4}))
	})

	DescribeTable("fails and returns an empty platform",
		func(key string, expectedErr string, objects ...runtime.Object) {
			resolved, err := resolve(platformFrom(key, false, config.Accelerators{"nvidia-l4": inlineT4}), objects...)

			Expect(err).To(MatchError(ContainSubstring(expectedErr)))
			Expect(resolved).To(Equal(config.Platform{}))
		},
		Entry("for a missing ConfigMap", "accelerators.yaml", `failed to get accelerators ConfigMap "accelerators"`),
		Entry("for a missing key", "other.yaml", `has no key "other.yaml"`, configMap(acceleratorsYAML)),
		Entry("for an accelerator without resourceType", "accelerators.yaml", `accelerator "nvidia-t4" has no resourceType`,
			configMap(map[string]string{"accelerators.yaml": "nvidia-t4:\n  nodeSelector: {}\n"})),
		Entry("for an unknown field", "accelerators.yaml", `unknown field "nodeSelectors"`,
			configMap(map[string]string{"accelerators.yaml": "nvidia-t4:\n  resourceType: nvidia.com/gpu\n  nodeSelectors: {}\n"})),
	)
})
