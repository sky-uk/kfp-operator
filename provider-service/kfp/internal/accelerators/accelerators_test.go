//go:build unit

package accelerators

import (
	"context"
	"errors"

	"github.com/kubeflow/pipelines/kubernetes_platform/go/kubernetesplatform"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/config"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/mocks"
	"github.com/stretchr/testify/mock"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"
)

var _ = Describe("Accelerator resolution", func() {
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
	acceleratorsData := map[string]string{"accelerators.yaml": acceleratorsYAML}
	notFound := apierrors.NewNotFound(schema.GroupResource{Resource: "configmaps"}, "accelerators")

	platformFrom := func(key string, optional bool, inline config.Accelerators) config.Platform {
		ref := &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "accelerators"}, Key: key, Optional: &optional}
		return config.Platform{Accelerators: inline, AcceleratorsFrom: &config.AcceleratorsSource{ConfigMapKeyRef: ref}}
	}
	withoutOptional := func(platform config.Platform) config.Platform {
		platform.AcceleratorsFrom.ConfigMapKeyRef.Optional = nil
		return platform
	}

	Describe("resolve (policy, mock reader)", func() {
		readerReturning := func(data map[string]string, err error) *mocks.MockConfigMapReader {
			reader := &mocks.MockConfigMapReader{}
			reader.On("Data", mock.Anything, "accelerators").Return(data, err)
			return reader
		}
		resolveFrom := func(reader configMapReader, platform config.Platform) (config.Platform, error) {
			return resolve(context.Background(), reader, platform)
		}

		When("the platform has no acceleratorsFrom", func() {
			It("returns the platform unchanged without reading a ConfigMap", func() {
				platform := config.Platform{Accelerators: config.Accelerators{"example-gpu": inlineGPU}}
				reader := &mocks.MockConfigMapReader{}

				resolved, err := resolveFrom(reader, platform)

				Expect(err).ToNot(HaveOccurred())
				Expect(resolved).To(Equal(platform))
				reader.AssertNotCalled(GinkgoT(), "Data", mock.Anything, mock.Anything)
			})
		})

		When("the platform has acceleratorsFrom", func() {
			It("reads the ConfigMap named by the source with the given context", func() {
				type ctxKey struct{}
				ctx := context.WithValue(context.Background(), ctxKey{}, "marker")
				reader := &mocks.MockConfigMapReader{}
				reader.On("Data", mock.MatchedBy(func(received context.Context) bool {
					return received.Value(ctxKey{}) == "marker"
				}), "accelerators").Return(acceleratorsData, nil).Once()

				_, err := resolve(ctx, reader, platformFrom("accelerators.yaml", false, nil))

				Expect(err).ToNot(HaveOccurred())
				reader.AssertExpectations(GinkgoT())
			})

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

						resolved, err = resolveFrom(readerReturning(acceleratorsData, nil), platform)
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

						resolved, err := resolveFrom(readerReturning(acceleratorsData, nil), platform)

						Expect(err).ToNot(HaveOccurred())
						Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": inlineGPU}))
					})
				})

				When("there are no inline accelerators", func() {
					It("returns the ConfigMap's accelerators", func() {
						platform := platformFrom("accelerators.yaml", false, nil)

						resolved, err := resolveFrom(readerReturning(acceleratorsData, nil), platform)

						Expect(err).ToNot(HaveOccurred())
						Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": l4}))
					})
				})

				When("the key's value is empty", func() {
					It("returns the inline accelerators", func() {
						platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

						resolved, err := resolveFrom(readerReturning(map[string]string{"accelerators.yaml": ""}, nil), platform)

						Expect(err).ToNot(HaveOccurred())
						Expect(resolved.Accelerators).To(Equal(config.Accelerators{"example-gpu": inlineGPU}))
					})
				})

				When("the source is optional", func() {
					It("adds the ConfigMap's accelerators", func() {
						platform := platformFrom("accelerators.yaml", true, config.Accelerators{"example-gpu": inlineGPU})

						resolved, err := resolveFrom(readerReturning(acceleratorsData, nil), platform)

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

						resolved, err := resolveFrom(readerReturning(nil, notFound), platform)

						Expect(err).ToNot(HaveOccurred())
						Expect(resolved).To(Equal(platform))
					})
				})

				When("the source is required", func() {
					It("fails and returns an empty platform", func() {
						platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

						resolved, err := resolveFrom(readerReturning(nil, notFound), platform)

						Expect(err).To(MatchError(notFound))
						Expect(resolved).To(Equal(config.Platform{}))
					})
				})

				When("the source does not say whether it is optional", func() {
					It("fails and returns an empty platform", func() {
						platform := withoutOptional(platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU}))

						resolved, err := resolveFrom(readerReturning(nil, notFound), platform)

						Expect(err).To(MatchError(notFound))
						Expect(resolved).To(Equal(config.Platform{}))
					})
				})
			})

			When("the ConfigMap does not have the key", func() {
				When("the source is optional", func() {
					It("returns the platform unchanged", func() {
						platform := platformFrom("other.yaml", true, config.Accelerators{"example-gpu": inlineGPU})
						platform.Kubernetes = kubernetes

						resolved, err := resolveFrom(readerReturning(acceleratorsData, nil), platform)

						Expect(err).ToNot(HaveOccurred())
						Expect(resolved).To(Equal(platform))
					})
				})

				When("the source is required", func() {
					It("fails and returns an empty platform", func() {
						platform := platformFrom("other.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

						resolved, err := resolveFrom(readerReturning(acceleratorsData, nil), platform)

						Expect(err).To(MatchError(ContainSubstring(`has no key "other.yaml"`)))
						Expect(resolved).To(Equal(config.Platform{}))
					})
				})

				When("the source does not say whether it is optional", func() {
					It("fails and returns an empty platform", func() {
						platform := withoutOptional(platformFrom("other.yaml", false, config.Accelerators{"example-gpu": inlineGPU}))

						resolved, err := resolveFrom(readerReturning(acceleratorsData, nil), platform)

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

						resolved, err := resolveFrom(readerReturning(map[string]string{"accelerators.yaml": accelerators}, nil), platform)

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

			When("reading the ConfigMap fails for a reason other than not found", func() {
				readerErr := errors.New("reader failed")

				When("the source is required", func() {
					It("fails and returns an empty platform", func() {
						platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

						resolved, err := resolveFrom(readerReturning(nil, readerErr), platform)

						Expect(err).To(MatchError(readerErr))
						Expect(resolved).To(Equal(config.Platform{}))
					})
				})

				When("the source is optional", func() {
					It("still fails and returns an empty platform", func() {
						platform := platformFrom("accelerators.yaml", true, config.Accelerators{"example-gpu": inlineGPU})

						resolved, err := resolveFrom(readerReturning(nil, readerErr), platform)

						Expect(err).To(MatchError(readerErr))
						Expect(resolved).To(Equal(config.Platform{}))
					})
				})
			})
		})
	})

	Describe("Resolve (dynamic client)", func() {
		When("the ConfigMap holds the key", func() {
			It("adds the ConfigMap's accelerators to the inline ones", func() {
				platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})
				client := newFakeClient(configMapWith("accelerators", namespace, acceleratorsData))

				resolved, err := Resolve(context.Background(), client, namespace, platform)

				Expect(err).ToNot(HaveOccurred())
				Expect(resolved.Accelerators).To(Equal(config.Accelerators{"nvidia-t4": t4, "nvidia-l4": l4, "example-gpu": inlineGPU}))
			})
		})

		When("the ConfigMap does not exist", func() {
			When("the source is optional", func() {
				It("returns the platform unchanged", func() {
					platform := platformFrom("accelerators.yaml", true, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := Resolve(context.Background(), newFakeClient(), namespace, platform)

					Expect(err).ToNot(HaveOccurred())
					Expect(resolved).To(Equal(platform))
				})
			})

			When("the source is required", func() {
				It("fails with a not found error and returns an empty platform", func() {
					platform := platformFrom("accelerators.yaml", false, config.Accelerators{"example-gpu": inlineGPU})

					resolved, err := Resolve(context.Background(), newFakeClient(), namespace, platform)

					Expect(err).To(MatchError(ContainSubstring(`failed to get accelerators ConfigMap "accelerators"`)))
					Expect(apierrors.IsNotFound(err)).To(BeTrue())
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})
		})

		When("getting the ConfigMap fails for a reason other than not found", func() {
			When("the source is optional", func() {
				It("still fails and returns an empty platform", func() {
					platform := platformFrom("accelerators.yaml", true, config.Accelerators{"example-gpu": inlineGPU})
					client := newFakeClient()
					client.PrependReactor("get", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
						return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "accelerators", errors.New("denied"))
					})

					resolved, err := Resolve(context.Background(), client, namespace, platform)

					Expect(apierrors.IsForbidden(err)).To(BeTrue())
					Expect(resolved).To(Equal(config.Platform{}))
				})
			})
		})
	})
})
