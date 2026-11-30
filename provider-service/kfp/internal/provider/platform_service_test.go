//go:build unit

package provider

import (
	"github.com/kubeflow/pipelines/kubernetes_platform/go/kubernetesplatform"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sky-uk/kfp-operator/provider-service/base/pkg/server/resource"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/config"
)

var _ = Describe("DefaultPlatformService", func() {
	var (
		result resource.CompiledPipeline
		err    error
	)

	pipelineRequestingT4 := resource.CompiledPipeline(`deploymentSpec:
  executors:
    exec-train:
      container:
        image: trainer
        resources:
          accelerator:
            resourceCount: '1'
            resourceType: nvidia-t4
pipelineInfo:
  name: test
root: {}
schemaVersion: 2.1.0
`)
	pipelineWithUnknownField := resource.CompiledPipeline("unknownField: true\n")

	t4Accelerator := config.Accelerators{
		"nvidia-t4": {ResourceType: "nvidia.com/gpu"},
	}
	t4AcceleratorWithNodeSelector := config.Accelerators{
		"nvidia-t4": {
			ResourceType: "nvidia.com/gpu",
			NodeSelector: map[string]string{"example.com/gpu-type": "t4"},
		},
	}
	secretAsVolume := []*kubernetesplatform.SecretAsVolume{
		{SecretName: "cloud-credentials", MountPath: "/var/secrets/cloud"},
	}

	Context("Apply", func() {
		When("the platform has no accelerators and no Kubernetes settings", func() {
			BeforeEach(func() {
				result, err = NewDefaultPlatformService(config.Platform{}).Apply(pipelineWithUnknownField)
			})

			It("does not parse the pipeline", func() {
				Expect(err).ToNot(HaveOccurred())
			})

			It("returns the pipeline unchanged", func() {
				Expect(result).To(Equal(pipelineWithUnknownField))
			})
		})

		When("the platform has accelerators only", func() {
			It("replaces the requested accelerator type with the configured resourceType", func() {
				result, err := NewDefaultPlatformService(config.Platform{Accelerators: t4Accelerator}).Apply(pipelineRequestingT4)

				Expect(err).ToNot(HaveOccurred())
				Expect(string(result)).To(ContainSubstring("resourceType: nvidia.com/gpu"))
			})
		})

		When("the platform has Kubernetes settings only", func() {
			It("merges the settings into the container executor", func() {
				platform := config.Platform{
					Kubernetes: &kubernetesplatform.KubernetesExecutorConfig{SecretAsVolume: secretAsVolume},
				}

				result, err := NewDefaultPlatformService(platform).Apply(pipelineRequestingT4)

				Expect(err).ToNot(HaveOccurred())
				Expect(string(result)).To(ContainSubstring("secretName: cloud-credentials"))
			})
		})

		When("the platform has accelerators and Kubernetes settings that both set a node selector", func() {
			BeforeEach(func() {
				platform := config.Platform{
					Accelerators: t4AcceleratorWithNodeSelector,
					Kubernetes: &kubernetesplatform.KubernetesExecutorConfig{
						NodeSelector:   &kubernetesplatform.NodeSelector{Labels: map[string]string{"example.com/pool": "general"}},
						SecretAsVolume: secretAsVolume,
					},
				}
				result, err = NewDefaultPlatformService(platform).Apply(pipelineRequestingT4)
				Expect(err).ToNot(HaveOccurred())
			})

			It("uses the accelerator's node selector instead of the platform's", func() {
				Expect(string(result)).To(ContainSubstring("example.com/gpu-type: t4"))
				Expect(string(result)).ToNot(ContainSubstring("example.com/pool"))
			})

			It("still merges the platform's other settings", func() {
				Expect(string(result)).To(ContainSubstring("secretName: cloud-credentials"))
			})
		})

		When("the compiled pipeline contains an unknown field", func() {
			BeforeEach(func() {
				result, err = NewDefaultPlatformService(config.Platform{Accelerators: t4Accelerator}).Apply(pipelineWithUnknownField)
			})

			It("returns a parse error", func() {
				Expect(err).To(MatchError(ContainSubstring("failed to parse compiled pipeline")))
			})

			It("returns no pipeline", func() {
				Expect(result).To(BeNil())
			})
		})

		When("an executor requests an accelerator type that is not configured", func() {
			BeforeEach(func() {
				platform := config.Platform{
					Accelerators: config.Accelerators{"nvidia-l4": {ResourceType: "nvidia.com/gpu"}},
				}
				result, err = NewDefaultPlatformService(platform).Apply(pipelineRequestingT4)
			})

			It("returns a placement error naming the requested type", func() {
				Expect(err).To(MatchError(ContainSubstring("failed to place accelerators")))
				Expect(err).To(MatchError(ContainSubstring(`"nvidia-t4"`)))
			})

			It("returns no pipeline", func() {
				Expect(result).To(BeNil())
			})
		})
	})
})
