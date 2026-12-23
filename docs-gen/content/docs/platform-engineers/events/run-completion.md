---
title: "Run Completion Events"
linkTitle: "Run Completion Events"
description: "Technical specification for pipeline run completion event schemas and integration"
weight: 40
---

# Run Completion Events Reference

This section provides the canonical technical specification for run completion events in the KFP Operator, including event schemas, integration patterns, and system behavior.

Run completion events are created by a [`Provider`](../configuration/providers/overview) to signal the completion of a pipeline run, and is used to trigger downstream processes.
Within the operator this can be updating the status fields of resources such as their `synchronizationState` or `providerId`. Within the ML Ops ecosystem,
this can also be used to reload a serving instance of a model with the newly trained version.

![Model Serving]({{< param "subpath" >}}/master/images/run-completion.svg)

## Event Specification
The specification of the events follows [CloudEvents](https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/formats/json-format.md):

```json
{
  "id": "{{ UNIQUE_MESSAGE_ID }}",
  "specversion": "1.0",
  "source": "{{ EVENT_SOURCE_NAME }}",
  "type": "org.kubeflow.pipelines.run-completion",
  "datacontenttype": "application/json",
  "data": {
    "provider": "{{ PROVIDER_NAMESPACE }}/{{ PROVIDER_NAME }}",
    "status": "succeeded|failed",
    "pipelineName": "{{ PIPELINE_NAMESPACE }}/{{ PIPELINE_NAME }}",
    "artifacts": [
      {
        "name": "serving-model",
        "location": "gs://{{ ARTIFACT_LOCATION }}"
      }
    ],
    "runStartTime": "{{ START_TIME }}",
    "runEndTime": "{{ END_TIME }}"
  }
}
```

## Using Events
The KFP-Operator Events system provides a [NATS Event bus](https://nats.io/) in the operator namespace to consume events from.
To use it, users can create an Argo-Events [NATS Eventsource](https://argoproj.github.io/argo-events/eventsources/setup/nats/) as follows:
This example uses the default NATS Streaming bus:

```yaml
apiVersion: argoproj.io/v1alpha1
kind: EventSource
metadata:
  name: run-completion
spec:
  nats:
    run-completion:
      jsonBody: true
      subject: events
      url: nats://eventbus-kfp-operator-events-stan-svc.kfp-operator.svc:4222
```

### Using JetStream

To select a managed JetStream bus for run-completion events, enable both status feedback and the trigger,
and set `statusFeedback.eventBus.jetstream.enabled: true`. Set
`statusFeedback.eventBus.jetstream.version` to a version configured in the installed Argo Events controller
(the default is `2.9.12`). The existing `statusFeedback.eventBus.persistence` settings also apply to JetStream.

Argo Events creates the bus's client credentials and TLS CA in the operator namespace. The trigger mounts
the generated client-auth Secret and only the CA certificate from the server Secret; it connects to
`eventbus-<release>-events-js-svc.<operator-namespace>.svc:4222`. It reads those files at startup: restart
the trigger after credentials or the CA change. Secret rotation and recovery have not yet been validated.

The NATS EventSource example above is specific to the legacy bus. An EventSource subscribing directly to
the JetStream-backed operator bus must use that bus's generated client credentials and CA and its `-js-svc`
address. The generated `client-auth` key contains both credentials as YAML, but the NATS EventSource's
basic-auth fields select separate Secret keys. Those values must be securely extracted and provisioned as
separate keys for the EventSource. Kubernetes Secrets are namespace-scoped, so an EventSource in another
namespace also needs the credentials and CA securely provisioned there. Its own EventBus, used to forward
events to Sensors, is separate from the operator bus. This integration has not yet been validated end to end.

Switching an existing bus requires a planned migration: NATS Streaming and JetStream have different
resources and storage, and old messages are not migrated by this setting. The trigger still publishes
Core NATS messages; selecting JetStream and PVCs alone does not guarantee durable publishing or delivery.

A sensor for the pipeline `penguin-pipeline` could look as follows:

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Sensor
metadata:
  name: penguin-pipeline-model-update
spec:
  dependencies:
    - name: run-completion
      eventSourceName: run-completion
      eventName: run-completion
      filters:
        data:
          - path: body.status
            type: string
            comparator: "="
            value:
              - "succeeded"
          - path: body.pipelineName
            type: string
            comparator: "="
            value:
              - "penguin-pipeline"
  triggers:
    - template:
        name: log
        log: {}
```

For more information and an in-depth example, see the [Quickstart Guide](../../examples/pipeline_training/#5-optional-deploy-newly-trained-models) and [Argo-Events Documentation](https://argoproj.github.io/argo-events/).

Make sure to provide an event bus for the eventsource and the sensor to connect to.
You can define a default event bus, which does not require further configuration on either end, as follows:

```yaml
apiVersion: argoproj.io/v1alpha1
kind: EventBus
metadata:
  name: default
spec:
  jetstream:
    version: "2.9.12"
```

Select a version supported by the installed Argo Events controller.
