ifndef commons-include
define commons-include
endef

PROJECT_DIR := $(shell dirname $(abspath $(lastword $(MAKEFILE_LIST))))
export PATH := $(PATH):$(PROJECT_DIR)/bin

# go-install will 'go install' any package $2 and install it to $1.
PROJECT_DIR := $(shell dirname $(abspath $(lastword $(MAKEFILE_LIST))))
export PATH := $(PATH):$(PROJECT_DIR)/bin

define go-install
GOBIN=$(PROJECT_DIR)/bin go install $(2)
endef

protoc-gen-go:
	$(call go-install,$(PROJECT_DIR)/bin/protoc-gen-go,google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.10)
	$(call go-install,$(PROJECT_DIR)/bin/protoc-gen-go-grpc,google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1)

# envtest binaries (kube-apiserver, etcd) for the decoupled tests.
# The Kubernetes minor version is taken from k8s.io/api and the setup-envtest version from controller-runtime, both as pinned in go.mod.
ENVTEST_K8S_VERSION ?= $(shell go list -m -f '{{.Version}}' k8s.io/api | sed -E 's/^v0\.([0-9]+)\..*/1.\1/')
ENVTEST_VERSION ?= $(shell go list -m -f '{{.Version}}' sigs.k8s.io/controller-runtime)
ENVTEST = $(PROJECT_DIR)/bin/setup-envtest

setup-envtest:
	$(call go-install,$(ENVTEST),sigs.k8s.io/controller-runtime/tools/setup-envtest@$(ENVTEST_VERSION))

# Prefix a command with this to run it against the envtest binaries, e.g. $(ENVTEST_ASSETS) go test ...
ENVTEST_ASSETS = KUBEBUILDER_ASSETS="$$($(ENVTEST) use $(ENVTEST_K8S_VERSION) -p path)"

# Keep the targets above from becoming the default goal of the including Makefile.
.DEFAULT_GOAL :=

endif # commons-include
