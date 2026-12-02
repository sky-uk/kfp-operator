//go:build unit

package accelerators

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"
)

var _ = Describe("dynamicConfigMapReader", func() {
	const namespace = "kfp-operator"

	When("the ConfigMap exists", func() {
		It("returns its data", func() {
			reader := newConfigMapReader(newFakeClient(configMapWith("accelerators", namespace, map[string]string{"accelerators.yaml": "nvidia-t4: {}"})), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).ToNot(HaveOccurred())
			Expect(data).To(Equal(map[string]string{"accelerators.yaml": "nvidia-t4: {}"}))
		})
	})

	When("several ConfigMaps exist", func() {
		It("returns the data of the named one", func() {
			reader := newConfigMapReader(newFakeClient(
				configMapWith("other", namespace, map[string]string{"accelerators.yaml": "other"}),
				configMapWith("accelerators", namespace, map[string]string{"accelerators.yaml": "named"}),
			), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).ToNot(HaveOccurred())
			Expect(data).To(Equal(map[string]string{"accelerators.yaml": "named"}))
		})
	})

	When("the ConfigMap has no data", func() {
		It("returns no data", func() {
			reader := newConfigMapReader(newFakeClient(configMapWith("accelerators", namespace, nil)), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).ToNot(HaveOccurred())
			Expect(data).To(BeEmpty())
		})
	})

	When("the ConfigMap does not exist", func() {
		It("fails with a not found error", func() {
			reader := newConfigMapReader(newFakeClient(), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).To(MatchError(ContainSubstring(`failed to get accelerators ConfigMap "accelerators"`)))
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
			Expect(data).To(BeNil())
		})
	})

	When("the ConfigMap is in another namespace", func() {
		It("fails with a not found error", func() {
			reader := newConfigMapReader(newFakeClient(configMapWith("accelerators", "other", map[string]string{"accelerators.yaml": "nvidia-t4: {}"})), namespace)

			_, err := reader.Data(context.Background(), "accelerators")

			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		})
	})

	When("getting the ConfigMap fails for a reason other than not found", func() {
		It("fails with that error", func() {
			client := newFakeClient()
			client.PrependReactor("get", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "accelerators", errors.New("denied"))
			})
			reader := newConfigMapReader(client, namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).To(MatchError(ContainSubstring(`failed to get accelerators ConfigMap "accelerators"`)))
			Expect(apierrors.IsForbidden(err)).To(BeTrue())
			Expect(data).To(BeNil())
		})
	})

	When("the ConfigMap's data is not a map of strings", func() {
		It("fails", func() {
			malformed := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "v1",
				"kind":       "ConfigMap",
				"metadata":   map[string]any{"name": "accelerators", "namespace": namespace},
				"data":       map[string]any{"accelerators.yaml": int64(1)},
			}}
			reader := newConfigMapReader(newFakeClient(malformed), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).To(MatchError(ContainSubstring(`invalid accelerators ConfigMap "accelerators"`)))
			Expect(errors.Unwrap(err)).To(HaveOccurred())
			Expect(data).To(BeNil())
		})
	})
})
