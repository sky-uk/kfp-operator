//go:build unit

package platform

import (
	"context"
	"errors"

	"github.com/kubeflow/pipelines/kubernetes_platform/go/kubernetesplatform"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/config"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

var _ = Describe("ResolveAccelerators", func() {
	const namespace = "kfp-operator"
	t4 := config.Accelerator{ResourceType: "nvidia.com/gpu", NodeSelector: map[string]string{"nvidia.com/gpu-type": "t4"}}
	l4 := config.Accelerator{ResourceType: "nvidia.com/gpu", NodeSelector: map[string]string{"nvidia.com/gpu-type": "l4"}}
	inlineGPU := config.Accelerator{ResourceType: "example.com/gpu"}
	kubernetes := &kubernetesplatform.KubernetesExecutorConfig{
		NodeSelector: &kubernetesplatform.NodeSelector{Labels: map[string]string{"pool": "ml"}},
	}

	const acceleratorsYAML = `
nvidia-t4:
  resourceType: nvidia.com/gpu
  nodeSelector:
    nvidia.com/gpu-type: t4
nvidia-l4:
  resourceType: nvidia.com/gpu
  nodeSelector:
    nvidia.com/gpu-type: l4
`

	configMap := func(data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "accelerators", Namespace: namespace}, Data: data}
	}
	acceleratorsConfigMap := func() *corev1.ConfigMap {
		return configMap(map[string]string{"accelerators.yaml": acceleratorsYAML})
	}
	platformFrom := func(key string, optional bool, inline config.Accelerators) config.Platform {
		ref := &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "accelerators"}, Key: key, Optional: &optional}
		return config.Platform{Accelerators: inline, AcceleratorsFrom: &config.AcceleratorsSource{ConfigMapKeyRef: ref}}
	}
	withoutOptional := func(platform config.Platform) config.Platform {
		platform.AcceleratorsFrom.ConfigMapKeyRef.Optional = nil
		return platform
	}
	newClient := func(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		return dynamicfake.NewSimpleDynamicClient(scheme, objects...)
	}
	resolve := func(platform config.Platform, objects ...runtime.Object) (config.Platform, error) {
		return ResolveAccelerators(context.Background(), newClient(objects...), namespace, platform)
	}

	When("the platform has no acceleratorsFrom", func() {
		It("returns the platform unchanged", func() {
			platform := config.Platform{Accelerators: config.Accelerators{"example-gpu": inlineGPU}}

			resolved, err := resolve(platform, acceleratorsConfigMap())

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
					platform.Kubernetes = kubernetes

					resolved, err = resolve(platform, acceleratorsConfigMap())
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
				It("replaces the ConfigMap's accelerator with the inline one", func() {
					platform := platformFrom("accelerators.yaml", false, config.Accelerators{"nvidia-l4": inlineGPU})

					resolved, err := resolve(platform, acceleratorsConfigMap())

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": inlineGPU}))
				})
			})

			When("there are no inline accelerators", func() {
				It("returns the ConfigMap's accelerators", func() {
					platform := platformFrom("accelerators.yaml", false, nil)

					resolved, err := resolve(platform, acceleratorsConfigMap())

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": l4}))
				})
			})

			When("the key's value is empty", func() {
				It("returns the inline accelerators", func() {
					platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform, configMap(map[string]string{"accelerators.yaml": ""}))

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved.Accelerators).To(Equal(config.Accelerators{"example-gpu": inlineGPU}))
				})
			})

			When("the source is optional", func() {
				It("adds the ConfigMap's accelerators", func() {
					platform := platformFrom("accelerators.yaml", true, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform, acceleratorsConfigMap())

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": l4, "example-gpu": inlineGPU}))
				})
			})
		})

		When("the ConfigMap does not exist", func() {
			When("the source is optional", func() {
				It("returns the platform unchanged", func() {
					platform := platformFrom("accelerators.yaml", true, config.Accelerators{"example-gpu": inlineGPU})
					platform.Kubernetes = kubernetes

					resolved, err := resolve(platform)

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved).To(Equal(platform))
				})
			})

			When("the source is required", func() {
				It("fails and returns an empty platform", func() {
					platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform)

					Expect(err).To(MatchError(ContainSubstring(`failed to get accelerators ConfigMap "accelerators"`)))
					Expect(apierrors.IsNotFound(err)).To(BeTrue())
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})

			When("the source does not say whether it is optional", func() {
				It("fails and returns an empty platform", func() {
					platform := withoutOptional(platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU}))

					resolved, err := resolve(platform)

					Expect(err).To(MatchError(ContainSubstring(`failed to get accelerators ConfigMap "accelerators"`)))
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})
		})

		When("the ConfigMap does not have the key", func() {
			When("the source is optional", func() {
				It("returns the platform unchanged", func() {
					platform := platformFrom("other.yaml", true, config.Accelerators{"example-gpu": inlineGPU})
					platform.Kubernetes = kubernetes

					resolved, err := resolve(platform, acceleratorsConfigMap())

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved).To(Equal(platform))
				})
			})

			When("the source is required", func() {
				It("fails and returns an empty platform", func() {
					platform := platformFrom("other.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform, acceleratorsConfigMap())

					Expect(err).To(MatchError(ContainSubstring(`has no key "other.yaml"`)))
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})

			When("the source does not say whether it is optional", func() {
				It("fails and returns an empty platform", func() {
					platform := withoutOptional(platformFrom("other.yaml", false, config.Accelerators{"example-gpu": inlineGPU}))

					resolved, err := resolve(platform, acceleratorsConfigMap())

					Expect(err).To(MatchError(ContainSubstring(`has no key "other.yaml"`)))
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})
		})

		When("the ConfigMap holds invalid accelerators", func() {
			invalidAccelerators := []any{
				Entry("for YAML that cannot be parsed",
					"nvidia-t4: [",
					`error converting YAML to JSON`),
				Entry("for an accelerator without a resourceType", `
nvidia-t4:
  nodeSelector: {}
`, `accelerator "nvidia-t4" has no resourceType`),
				Entry("for an unknown field", `
nvidia-t4:
  resourceType: nvidia.com/gpu
  nodeSelectors: {}
`, `unknown field "nodeSelectors"`),
			}
			failsWith := func(optional bool) func(string, string) {
				return func(accelerators string, expectedErr string) {
					platform := platformFrom("accelerators.yaml", optional, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := resolve(platform, configMap(map[string]string{"accelerators.yaml": accelerators}))

					Expect(err).To(MatchError(ContainSubstring(`invalid accelerators in ConfigMap "accelerators"`)))
					Expect(errors.Unwrap(err)).To(MatchError(ContainSubstring(expectedErr)))
					Expect(resolved).To(Equal(config.Platform{}))
				}
			}

			When("the source is required", func() {
				DescribeTable("fails and returns an empty platform", append([]any{failsWith(false)}, invalidAccelerators...)...)
			})

			When("the source is optional", func() {
				DescribeTable("still fails and returns an empty platform", append([]any{failsWith(true)}, invalidAccelerators...)...)
			})
		})

		When("the ConfigMap's data is not a map of strings", func() {
			It("fails and returns an empty platform", func() {
				platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})
				malformed := &unstructured.Unstructured{Object: map[string]any{
					"apiVersion": "v1",
					"kind":       "ConfigMap",
					"metadata":   map[string]any{"name": "accelerators", "namespace": namespace},
					"data":       map[string]any{"accelerators.yaml": int64(1)},
				}}

				resolved, err := resolve(platform, malformed)

				Expect(err).To(MatchError(ContainSubstring(`invalid accelerators ConfigMap "accelerators"`)))
				Expect(errors.Unwrap(err)).To(HaveOccurred())
				Expect(resolved).To(Equal(config.Platform{}))
			})
		})

		When("getting the ConfigMap fails for a reason other than not found", func() {
			When("the source is optional", func() {
				It("still fails and returns an empty platform", func() {
					platform := platformFrom("accelerators.yaml", true, config.Accelerators{"example-gpu": inlineGPU})
					client := newClient()
					client.PrependReactor("get", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
						return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "accelerators", errors.New("denied"))
					})

					resolved, err := ResolveAccelerators(context.Background(), client, namespace, platform)

					Expect(err).To(MatchError(ContainSubstring(`failed to get accelerators ConfigMap "accelerators"`)))
					Expect(apierrors.IsForbidden(err)).To(BeTrue())
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})
		})
	})
})
