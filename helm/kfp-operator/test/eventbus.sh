#!/usr/bin/env bash
set -euo pipefail

helm=$1
yq=$2
output=$(mktemp)
trap 'rm -f "$output"' EXIT

render() {
  "$helm" template custom helm/kfp-operator \
    --set fullnameOverride=custom \
    --set namespace.name=test-namespace \
    --set statusFeedback.enabled=true \
    --set runcompletionEventTrigger.enabled=true "$@" > "$output"
}

expect() {
  local actual
  actual=$("$yq" -r "$1" "$output")
  if [[ "$actual" != "$2" ]]; then
    printf 'Expected %s, got %s for %s\n' "$2" "$actual" "$1" >&2
    exit 1
  fi
}

bus='select(.kind == "EventBus" and .metadata.name == "custom-events")'
config='select(.kind == "ConfigMap" and .metadata.name == "custom-run-completion-event-trigger") | .data."config.yaml" | from_yaml'
deployment='select(.kind == "Deployment" and .metadata.name == "custom-run-completion-event-trigger")'

render --set statusFeedback.eventBus.persistence.enabled=true
expect "$bus | .spec.nats.native.persistence.volumeSize" '10Gi'
expect "$bus | .spec.jetstream" 'null'
expect "$config | .natsConfig.serverConfig.host" 'eventbus-custom-events-stan-svc'
expect "$config | .natsConfig.auth" 'null'
expect "$deployment | (.spec.template.spec.volumes | map(select(.name == \"nats-client-auth\" or .name == \"nats-ca\")) | length)" '0'

render --set statusFeedback.eventBus.jetstream.enabled=true \
  --set statusFeedback.eventBus.jetstream.version=2.10.0 \
  --set statusFeedback.eventBus.persistence.enabled=true \
  --set statusFeedback.eventBus.persistence.size=2Gi \
  --set statusFeedback.eventBus.persistence.storageClassName=custom-storage
expect "$bus | .spec.nats" 'null'
expect "$bus | .spec.jetstream.version" '2.10.0'
expect "$bus | .spec.jetstream.persistence.volumeSize" '2Gi'
expect "$bus | .spec.jetstream.persistence.accessMode" 'ReadWriteOnce'
expect "$bus | .spec.jetstream.persistence.storageClassName" 'custom-storage'
expect "$config | .natsConfig.serverConfig.host" 'eventbus-custom-events-js-svc.test-namespace.svc'
expect "$config | .natsConfig.auth.clientAuthFile" '/etc/nats/client/client-auth'
expect "$config | .natsConfig.auth.caFile" '/etc/nats/ca/ca.crt'
expect "$deployment | .spec.template.spec.volumes[] | select(.name == \"nats-client-auth\") | .secret.secretName" 'eventbus-custom-events-js-client-auth'
expect "$deployment | .spec.template.spec.volumes[] | select(.name == \"nats-ca\") | .secret.secretName" 'eventbus-custom-events-js-server'
expect "$deployment | .spec.template.spec.volumes[] | select(.name == \"nats-ca\") | .secret.items | length" '1'
expect "$deployment | .spec.template.spec.volumes[] | select(.name == \"nats-ca\") | .secret.items[0].key" 'ca-cert'

render --set statusFeedback.eventBus.jetstream.enabled=true
expect "$bus | .spec.jetstream.persistence" 'null'
expect "$bus | .spec.jetstream.securityContext.fsGroup" 'null'
