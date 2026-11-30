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
	l4 := config.Accelerator{ResourceType: "nvidia.com/gpu"}
	inlineGPU := config.Accelerator{ResourceType: "example.com/gpu"}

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

	When("the platform has no acceleratorsFrom", func() {
		It("returns the platform unchanged", func() {
			platform := config.Platform{Accelerators: config.Accelerators{"example-gpu": inlineGPU}}

			resolved, err := resolve(platform, configMap(acceleratorsYAML))

			Expect(err).ToNot(HaveOccurred())
			Expect(resolved).To(Equal(platform))
		})
	})

	When("the platform has acceleratorsFrom", func() {
		When("the ConfigMap holds the key", func() {
			When("the inline accelerators have other types", func() {
				var (
					platform config.Platform
					resolved config.Platform
					err      error
				)

				BeforeEach(func() {
					platform = platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})
					platform.Kubernetes = &kubernetesplatform.KubernetesExecutorConfig{
						NodeSelector: &kubernetesplatform.NodeSelector{Labels: map[string]string{"pool": "ml"}},
					}

					resolved, err = resolve(platform, configMap(acceleratorsYAML))
				})

				It("adds the ConfigMap's accelerators to the inline ones", func() {
					Expect(err).ToNot(HaveOccurred())
					Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": l4, "example-gpu": inlineGPU}))
				})

				It("keeps the other platform settings", func() {
					Expect(resolved.Kubernetes).To(BeIdenticalTo(platform.Kubernetes))
					Expect(resolved.AcceleratorsFrom).To(BeIdenticalTo(platform.AcceleratorsFrom))
				})

				It("does not modify the platform it is given", func() {
					Expect(platform.Accelerators).To(Equal(config.Accelerators{"example-gpu": inlineGPU}))
				})
			})

			When("an inline accelerator has the same type as one in the ConfigMap", func() {
				It("uses the inline accelerator", func() {
					platform := platformFrom("accelerators.yaml", false, config.Accelerators{"nvidia-l4": inlineGPU})

					resolved, err := resolve(platform, configMap(acceleratorsYAML))

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": inlineGPU}))
				})
			})
		})

		When("the ConfigMap does not exist", func() {
			When("the source is optional", func() {
				It("keeps the inline accelerators", func() {
					platform := platformFrom("accelerators.yaml", true, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform)

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved.Accelerators).To(Equal(config.Accelerators{"example-gpu": inlineGPU}))
				})
			})

			When("the source is required", func() {
				It("fails and returns an empty platform", func() {
					platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform)

					Expect(err).To(MatchError(ContainSubstring(`failed to get accelerators ConfigMap "accelerators"`)))
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})
		})

		When("the ConfigMap does not have the key", func() {
			When("the source is required", func() {
				It("fails and returns an empty platform", func() {
					platform := platformFrom("other.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform, configMap(acceleratorsYAML))

					Expect(err).To(MatchError(ContainSubstring(`has no key "other.yaml"`)))
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})
		})

		When("the ConfigMap holds invalid accelerators", func() {
			DescribeTable("fails and returns an empty platform",
				func(accelerators string, expectedErr string) {
					platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform, configMap(map[string]string{"accelerators.yaml": accelerators}))

					Expect(err).To(MatchError(ContainSubstring(expectedErr)))
					Expect(resolved).To(Equal(config.Platform{}))
				},
				Entry("for an accelerator without a resourceType",
					"nvidia-t4:\n  nodeSelector: {}\n",
					`accelerator "nvidia-t4" has no resourceType`),
				Entry("for an unknown field",
					"nvidia-t4:\n  resourceType: nvidia.com/gpu\n  nodeSelectors: {}\n",
					`unknown field "nodeSelectors"`),
			)
		})
	})
})
