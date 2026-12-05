include common.mk
include version.mk
include newline.mk
include minikube.mk
include help.mk


# Image URL to use all building/pushing image targets
IMG ?= kfp-operator-controller

all: build

##@ General

# The help target prints out all targets with their descriptions organized
# beneath their categories. The categories are represented by '##@' and the
# target descriptions by '##'. The awk commands is responsible for reading the
# entire set of makefiles included in this invocation, looking for lines of the
# file as xyz: ## something, and then pretty-format the target and help. Then,
# if there's a line with ##@ something, that gets pretty-printed as a category.
# More info on the usage of ANSI control characters for terminal formatting:
# https://en.wikipedia.org/wiki/ANSI_escape_code#SGR_parameters
# More info on the awk command:
# http://linuxcommand.org/lc3_adv_awk.php

##@ Development

manifests: controller-gen ## Generate WebhookConfiguration, ClusterRole and CustomResourceDefinition objects.
	$(CONTROLLER_GEN) crd rbac:roleName=manager-role webhook paths="./apis/..." output:crd:artifacts:config=config/crd/bases

generate: controller-gen ## Generate code containing DeepCopy, DeepCopyInto, and DeepCopyObject method implementations.
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./apis/..."

HELM_VALUES_FRAGMENT = docs-gen/includes/master/reference/helm-values.md
HELM_PROVIDER_WORKFLOWS_VALUES_FRAGMENT = docs-gen/includes/master/reference/helm-provider-workflows-values.md
helm-docs: helm-docs-cmd ## Generate the Helm values docs fragments from values.yaml
	$(HELM_DOCS) --chart-search-root helm/kfp-operator -t helm-values.md.gotmpl -o ../../$(HELM_VALUES_FRAGMENT)
	$(HELM_DOCS) --chart-search-root helm/kfp-operator/charts/kfp-provider-workflows -t ../../helm-values.md.gotmpl -o ../../../../$(HELM_PROVIDER_WORKFLOWS_VALUES_FRAGMENT)

generate-grpc: ## Generate grpc services from proto files
	protoc --go_out=. --go_opt=paths=source_relative \
	--go-grpc_out=.  --go-grpc_opt=paths=source_relative \
	triggers/run-completion-event-trigger/proto/run_completion_event_trigger.proto

fmt: ## Run go fmt against code.
	go fmt ./...

vet: ## Run go vet against code.
	go vet ./...

mod-tidy: ## Run go mod tidy against code.
	go mod tidy

git-status-check: ## Check if there are uncommitted or untracked files
	@if [ -n "$$(git status -s)" ]; then echo "Uncommitted or untracked files: "; git status -s ; exit 1; fi

decoupled-test: manifests generate setup-envtest ## Run decoupled acceptance tests
	$(ENVTEST_ASSETS) go test ./controllers/pipelines/... -tags=decoupled -coverprofile cover.out
	go test ./controllers/webhook/... -tags=decoupled
	$(MAKE) -C provider-service decoupled-test

ARGO_VERSION=$(shell sed -n 's/[^ tab]*github.com\/argoproj\/argo-workflows\/v3 \(v[.0-9]*\)[^.0-9]*/\1/p' <go.mod)

# Cluster used for integration tests. Supported: minikube (default), kind
# e.g. make integration-test-all CLUSTER_TOOL=kind
CLUSTER_TOOL ?= minikube
CLUSTER_NAME ?= kfp-operator-tests
STUB_IMAGES = kfp-operator-stub-compiler kfp-operator-stub-provider-service

integration-test-cluster-minikube:
	minikube start -p $(CLUSTER_NAME) --registry-mirror="https://mirror.gcr.io"

integration-test-cluster-kind:
	kind get clusters | grep -qx $(CLUSTER_NAME) || kind create cluster --name $(CLUSTER_NAME) --wait 5m
	kind export kubeconfig --name $(CLUSTER_NAME)

integration-test-up: integration-test-cluster-$(CLUSTER_TOOL) ## Spin up a cluster (CLUSTER_TOOL=minikube|kind) for integration tests
	# Install Argo
	kubectl create namespace argo --dry-run=client -o yaml | kubectl apply -f -
	kubectl apply -n argo -f https://github.com/argoproj/argo-workflows/releases/download/${ARGO_VERSION}/quick-start-postgres.yaml
	# Install MinIO
	kubectl apply -n argo -f config/testing/minio.yaml
	kubectl wait -n argo deployment/workflow-controller --for condition=available --timeout=5m
	kubectl rollout status deployment/minio -n argo --timeout=5m
	# Create artifact bucket
	kubectl delete pod minio-setup -n argo --ignore-not-found
	kubectl run minio-setup --image=docker.io/bitnamilegacy/minio:2025.5.24-debian-12-r5 --restart=Never -n argo --command -- \
		sh -c 'mc alias set local http://minio:9000 admin password && mc mb --ignore-existing local/my-bucket'
	kubectl wait --for=jsonpath='{.status.phase}'=Succeeded pod/minio-setup -n argo --timeout=2m
	kubectl delete pod minio-setup -n argo --ignore-not-found
	# Proxy K8s API
	nohup kubectl proxy --port=8080 > /dev/null 2>&1 & echo $$! > config/testing/pids

# minikube builds straight into the cluster's docker daemon
integration-test-images-minikube:
	eval $$(minikube -p $(CLUSTER_NAME) docker-env) && \
	$(MAKE) -C compilers/stub docker-build && \
	$(MAKE) -C provider-service/stub docker-build

# kind builds for the host architecture (avoids emulation) and loads the images into the nodes
integration-test-images-kind:
	$(MAKE) -C compilers/stub docker-build GOARCH=$(shell go env GOARCH)
	$(MAKE) -C provider-service/stub docker-build GOARCH=$(shell go env GOARCH)
	kind load docker-image $(STUB_IMAGES) --name $(CLUSTER_NAME)

integration-test: manifests generate helm-cmd yq integration-test-images-$(CLUSTER_TOOL) ## Run integration tests
	kubectl apply -n argo -f config/testing/provider-deployment.yaml
	kubectl wait -n argo deployment/provider-test --for condition=available --timeout=5m
	kubectl apply -n argo -f config/testing/provider-service.yaml
	$(HELM) template kfp-operator-integration-tests helm/kfp-operator/charts/kfp-provider-workflows --values config/testing/integration-test-workflows-values.yaml | \
 		$(YQ) e 'select(.kind == "*WorkflowTemplate")' - | \
 		kubectl apply -f -
	go test ./controllers/pipelines/internal/workflowfactory/... -tags=integration --timeout 20m

integration-test-down-minikube:
	minikube delete -p $(CLUSTER_NAME)

integration-test-down-kind:
	kind delete cluster --name $(CLUSTER_NAME)

integration-test-down: ## Tear down the integration test cluster
	(cat config/testing/pids | xargs kill) || true
	$(MAKE) integration-test-down-$(CLUSTER_TOOL)

unit-test: manifests generate ## Run unit tests
	go test ./... -tags=unit

functional-test: ## Run functional tests
	$(MAKE) -C triggers/run-completion-event-trigger functional-test

test: fmt vet mod-tidy unit-test decoupled-test functional-test

test-compilers: ## Run all tests for compilers
	$(MAKE) -C compilers test-all

test-all: test helm-test-operator test-compilers integration-test-all  ## Run all tests

integration-test-all: ## Run all integration tests
	@set -e; \
	$(MAKE) -C compilers integration-test-all; \
	trap 'echo "Cleaning up integration environment..."; $(MAKE) integration-test-down' EXIT; \
	$(MAKE) integration-test-up; \
	$(MAKE) integration-test; \
	$(MAKE) -C provider-service integration-test;


##@ Build

build: generate fmt vet ## Build manager binary.
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -o bin/manager main.go

run: manifests generate fmt vet ## Run a controller from your host.
	go run ./main.go --zap-devel --config config/manager/controller_manager_config.yaml

website: helm-docs ## Build website
	$(MAKE) -C docs-gen build

##@ Deployment

install: manifests kustomize ## Install CRDs into the K8s cluster specified in ~/.kube/config.
	$(KUSTOMIZE) build config/crd | kubectl apply -f -

uninstall: manifests kustomize ## Uninstall CRDs from the K8s cluster specified in ~/.kube/config.
	$(KUSTOMIZE) build config/crd | kubectl delete -f -

deploy: manifests kustomize ## Deploy controller to the K8s cluster specified in ~/.kube/config.
	cd config/manager && $(KUSTOMIZE) edit set image controller=${IMG}
	$(KUSTOMIZE) build config/default | kubectl apply -f -

undeploy: ## Undeploy controller from the K8s cluster specified in ~/.kube/config.
	$(KUSTOMIZE) build config/default | kubectl delete -f -

##@ Tools

PROJECT_DIR := $(shell dirname $(abspath $(lastword $(MAKEFILE_LIST))))

DYFF = $(PROJECT_DIR)/bin/dyff
dyff: ## Download dyff locally if necessary.
	$(call go-install,$(DYFF),github.com/homeport/dyff/cmd/dyff@v1.4.5)

YQ = $(PROJECT_DIR)/bin/yq
yq: ## Download yq locally if necessary.
	$(call go-install,$(YQ),github.com/mikefarah/yq/v4@v4.45.1)

HELM := $(PROJECT_DIR)/bin/helm
# Can't be named helm because it's already a directory
helm-cmd: ## Download helm locally if necessary.
	$(call go-install,$(HELM),helm.sh/helm/v3/cmd/helm@v3.15.4)

CONTROLLER_GEN = $(PROJECT_DIR)/bin/controller-gen
controller-gen: ## Download controller-gen locally if necessary.
	$(call go-install,$(CONTROLLER_GEN),sigs.k8s.io/controller-tools/cmd/controller-gen@v0.19.0)

HELM_DOCS = $(PROJECT_DIR)/bin/helm-docs
helm-docs-cmd: ## Download helm-docs locally if necessary.
	$(call go-install,$(HELM_DOCS),github.com/norwoodj/helm-docs/cmd/helm-docs@v1.14.2)

KUSTOMIZE = $(PROJECT_DIR)/bin/kustomize
kustomize: ## Download kustomize locally if necessary.
	$(call go-install,$(KUSTOMIZE),sigs.k8s.io/kustomize/kustomize/v5@v5.8.1)

##@ Package
helm-package-operator: helm-cmd helm-test-operator ## Package and test operator helm-chart
	$(HELM) package helm/kfp-operator --version $(VERSION) --app-version $(VERSION) -d dist

helm-package: helm-package-operator helm-package-workflows ## Package operator and per-provider workflows helm-charts

helm-install-operator: helm-package-operator values.yaml ## Install operator (upgrades if already installed)
	$(HELM) upgrade --install -f values.yaml kfp-operator dist/kfp-operator-$(VERSION).tgz

helm-uninstall-operator: ## Uninstall operator
	$(HELM) uninstall kfp-operator

helm-upgrade-operator: helm-package-operator values.yaml ## Upgrade operator with helm chart
	$(HELM) upgrade -f values.yaml kfp-operator dist/kfp-operator-$(VERSION).tgz

# Per-provider workflows chart. Installed as an independent release, one per
# provider namespace. Override on the command line, e.g.:
#   make helm-install-workflows WORKFLOWS_RELEASE=kfp WORKFLOWS_NAMESPACE=kfp WORKFLOWS_VALUES=my-values.yaml
WORKFLOWS_RELEASE ?= kfp-provider-workflows
WORKFLOWS_NAMESPACE ?= $(WORKFLOWS_RELEASE)
WORKFLOWS_VALUES ?=
helm-package-workflows: helm-cmd ## Package the per-provider workflows helm-chart
	$(HELM) package helm/kfp-operator/charts/kfp-provider-workflows --version $(VERSION) --app-version $(VERSION) -d dist

helm-install-workflows: helm-package-workflows ## Install the workflows chart into a provider namespace
	$(HELM) upgrade --install $(WORKFLOWS_RELEASE) dist/kfp-provider-workflows-$(VERSION).tgz \
		--namespace $(WORKFLOWS_NAMESPACE) --create-namespace \
		$(if $(WORKFLOWS_VALUES),-f $(WORKFLOWS_VALUES),)

helm-uninstall-workflows: ## Uninstall the workflows chart from a provider namespace
	$(HELM) uninstall $(WORKFLOWS_RELEASE) --namespace $(WORKFLOWS_NAMESPACE)

ifeq ($(HELM_REPOSITORIES)$(OSS_HELM_REPOSITORIES),)
helm-publish:
	$(error OSS_HELM_REPOSITORIES or HELM_REPOSITORIES must be provided as space-separated lists of URLs)
else
ifdef NETRC_FILE
helm-publish:: $(NETRC_FILE)
endif

helm-publish:: helm-package ## Publish Helm chart to repositories
	$(foreach url,$(HELM_REPOSITORIES) $(OSS_HELM_REPOSITORIES),$(call helm-upload,$(url)))

define helm-upload
@echo "Publishing Helm charts to $(1)"
@if echo "$(1)" | grep -q "^oci://"; then \
	echo "Using Helm OCI push"; \
	helm push dist/kfp-operator-$(VERSION).tgz $(1); \
	helm push dist/kfp-provider-workflows-$(VERSION).tgz $(1); \
else \
	echo "Using curl upload"; \
	curl --fail --netrc-file $(NETRC_FILE) -T dist/kfp-operator-$(VERSION).tgz "$(1)"; \
	curl --fail --netrc-file $(NETRC_FILE) -T dist/kfp-provider-workflows-$(VERSION).tgz "$(1)"; \
fi
$(NEWLINE)
endef
endif

INDEXED_YAML := $(YQ) e --no-doc '{([.metadata.name, .kind] | join("-")): .}'
helm-test-operator: manifests helm-cmd kustomize yq dyff ## Test operator helm chart against kustomize
	$(eval TMP := $(shell mktemp -d))

	# Create yaml files with helm and kustomize.
	$(HELM) template helm/kfp-operator -f helm/kfp-operator/test/values.yaml > $(TMP)/helm
	$(KUSTOMIZE) build config/default > $(TMP)/kustomize
	# Because both tools create multi-document files, we have to convert them into '{name}-{kind}'-indexed objects to help the diff tools
	$(INDEXED_YAML) $(TMP)/helm > $(TMP)/helm_indexed
	$(INDEXED_YAML) $(TMP)/kustomize > $(TMP)/kustomize_indexed
	$(DYFF) between --set-exit-code $(TMP)/helm_indexed $(TMP)/kustomize_indexed
	rm -rf $(TMP)

##@ Containers

include docker-targets.mk

docker-build-compilers: ## Build all pipeline framework compiler images
	$(MAKE) -C compilers docker-build-all

docker-push-compilers: ## Publish all pipeline framework compiler images
	$(MAKE) -C compilers docker-push-all

docker-build-triggers: ## Build trigger docker images
	$(MAKE) -C triggers/run-completion-event-trigger docker-build

docker-push-triggers: ## Publish trigger docker images
	$(MAKE) -C triggers/run-completion-event-trigger docker-push

docker-build-providers: ## Build provider docker images
	$(MAKE) -C provider-service docker-build

docker-push-providers: ## Publish provider docker images
	$(MAKE) -C provider-service docker-push

docker-push-quickstart: ## Build and push quickstart docker images
	$(MAKE) -C docs-gen docker-push-quickstart

##@ Package

package-all: docker-build docker-build-compilers docker-build-triggers docker-build-providers helm-package website ## Build all packages

publish-all: docker-push docker-push-compilers docker-push-triggers docker-push-providers helm-publish ## Publish all packages

##@ CI

prBuild: test-all package-all git-status-check ## Run all tests and build all packages

cdBuild: prBuild publish-all docker-push-quickstart ## Run all tests, build all packages and publish them

cdVersion: version
