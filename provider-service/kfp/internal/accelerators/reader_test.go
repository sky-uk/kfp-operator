//go:build unit

package accelerators

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

var _ = Describe("dynamicConfigMapReader", func() {
	const namespace = "kfp-operator"

	newClient := func(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		return dynamicfake.NewSimpleDynamicClient(scheme, objects...)
	}
	configMap := func(namespace string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "accelerators", Namespace: namespace}, Data: data}
	}

	When("the ConfigMap exists", func() {
		It("returns its data", func() {
			reader := newConfigMapReader(newClient(configMap(namespace, map[string]string{"accelerators.yaml": "nvidia-t4: {}"})), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).ToNot(HaveOccurred())
			Expect(data).To(Equal(map[string]string{"accelerators.yaml": "nvidia-t4: {}"}))
		})
	})

	When("the ConfigMap has no data", func() {
		It("returns no data", func() {
			reader := newConfigMapReader(newClient(configMap(namespace, nil)), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).ToNot(HaveOccurred())
			Expect(data).To(BeEmpty())
		})
	})

	When("the ConfigMap does not exist", func() {
		It("fails with a not found error", func() {
			reader := newConfigMapReader(newClient(), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).To(MatchError(ContainSubstring(`failed to get accelerators ConfigMap "accelerators"`)))
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
			Expect(data).To(BeNil())
		})
	})

	When("the ConfigMap is in another namespace", func() {
		It("fails with a not found error", func() {
			reader := newConfigMapReader(newClient(configMap("other", map[string]string{"accelerators.yaml": "nvidia-t4: {}"})), namespace)

			_, err := reader.Data(context.Background(), "accelerators")

			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		})
	})

	When("getting the ConfigMap fails for a reason other than not found", func() {
		It("fails with that error", func() {
			client := newClient()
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
			reader := newConfigMapReader(newClient(malformed), namespace)

			data, err := reader.Data(context.Background(), "accelerators")

			Expect(err).To(MatchError(ContainSubstring(`invalid accelerators ConfigMap "accelerators"`)))
			Expect(errors.Unwrap(err)).To(HaveOccurred())
			Expect(data).To(BeNil())
		})
	})
})
