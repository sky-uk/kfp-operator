//go:build unit

package client

import (
	"context"
	"fmt"
	"github.com/stretchr/testify/mock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	pipelineshub "github.com/sky-uk/kfp-operator/apis/pipelines/hub"
	"github.com/sky-uk/kfp-operator/controllers/webhook"
	"github.com/sky-uk/kfp-operator/pkg/common"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/client/ml_metadata"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/mocks"
)

var _ = Context("gRPC Metadata Store", func() {
	var (
		mockMetadataStoreServiceClient mocks.MockMetadataStoreServiceClient
		store                          GrpcMetadataStore
		workflowName                   = common.RandomString()
	)

	BeforeEach(func() {
		mockMetadataStoreServiceClient = mocks.MockMetadataStoreServiceClient{}
		store = GrpcMetadataStore{
			metadataStoreServiceClient: &mockMetadataStoreServiceClient,
		}
	})

	Describe("GetArtifactsForRun", func() {
		var (
			contextId   = int64(123)
			executionId = int64(456)
			artifactId  = int64(789)
		)

		It("returns error if GetContextByTypeAndName fails", func() {
			mockMetadataStoreServiceClient.On(
				"GetContextByTypeAndName",
				mock.Anything,
				mock.Anything,
			).Return(nil, fmt.Errorf("context error"))

			_, err := store.GetArtifactsForRun(context.Background(), workflowName)
			Expect(err).To(HaveOccurred())
		})

		It("returns error if context is nil", func() {
			mockMetadataStoreServiceClient.On(
				"GetContextByTypeAndName",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetContextByTypeAndNameResponse{Context: nil}, nil)

			_, err := store.GetArtifactsForRun(context.Background(), workflowName)
			Expect(err).To(HaveOccurred())
		})

		It("returns error if GetExecutionsByContext fails", func() {
			mockMetadataStoreServiceClient.On(
				"GetContextByTypeAndName",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetContextByTypeAndNameResponse{Context: &ml_metadata.Context{Id: &contextId}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetExecutionsByContext",
				mock.Anything,
				mock.Anything,
			).Return(nil, fmt.Errorf("executions error"))

			_, err := store.GetArtifactsForRun(context.Background(), workflowName)
			Expect(err).To(HaveOccurred())
		})

		It("returns error if GetEventsByExecutionIDs fails", func() {
			mockMetadataStoreServiceClient.On(
				"GetContextByTypeAndName",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetContextByTypeAndNameResponse{Context: &ml_metadata.Context{Id: &contextId}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetExecutionsByContext",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetExecutionsByContextResponse{Executions: []*ml_metadata.Execution{{Id: &executionId}}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetEventsByExecutionIDs",
				mock.Anything,
				mock.Anything,
			).Return(nil, fmt.Errorf("events error"))

			_, err := store.GetArtifactsForRun(context.Background(), workflowName)
			Expect(err).To(HaveOccurred())
		})

		It("returns error if GetArtifactsByID fails", func() {
			eventType := ml_metadata.Event_OUTPUT
			mockMetadataStoreServiceClient.On(
				"GetContextByTypeAndName",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetContextByTypeAndNameResponse{Context: &ml_metadata.Context{Id: &contextId}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetExecutionsByContext",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetExecutionsByContextResponse{Executions: []*ml_metadata.Execution{{Id: &executionId}}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetEventsByExecutionIDs",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetEventsByExecutionIDsResponse{Events: []*ml_metadata.Event{{
				Type:        &eventType,
				ExecutionId: &executionId,
				ArtifactId:  &artifactId,
			}}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetArtifactsByID",
				mock.Anything,
				mock.Anything,
			).Return(nil, fmt.Errorf("artifacts error"))

			_, err := store.GetArtifactsForRun(context.Background(), workflowName)
			Expect(err).To(HaveOccurred())
		})

		It("returns empty if no artifacts found", func() {
			eventType := ml_metadata.Event_OUTPUT
			mockMetadataStoreServiceClient.On(
				"GetContextByTypeAndName",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetContextByTypeAndNameResponse{Context: &ml_metadata.Context{Id: &contextId}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetExecutionsByContext",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetExecutionsByContextResponse{Executions: []*ml_metadata.Execution{{Id: &executionId}}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetEventsByExecutionIDs",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetEventsByExecutionIDsResponse{Events: []*ml_metadata.Event{{
				Type:        &eventType,
				ExecutionId: &executionId,
				ArtifactId:  &artifactId,
			}}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetArtifactsByID",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetArtifactsByIDResponse{Artifacts: []*ml_metadata.Artifact{}}, nil)

			results, err := store.GetArtifactsForRun(context.Background(), workflowName)
			Expect(err).NotTo(HaveOccurred())
			Expect(results).To(BeEmpty())
		})

		DescribeTable("exposes MLMD metadata to artifact selectors", func(filter string, matches bool) {
			eventType := ml_metadata.Event_OUTPUT
			artifactUri := "artifact://example/output"
			mockMetadataStoreServiceClient.On(
				"GetContextByTypeAndName",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetContextByTypeAndNameResponse{Context: &ml_metadata.Context{Id: &contextId}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetExecutionsByContext",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetExecutionsByContextResponse{Executions: []*ml_metadata.Execution{{
				Id: &executionId,
				CustomProperties: map[string]*ml_metadata.Value{
					"display_name": {Value: &ml_metadata.Value_StringValue{StringValue: "component"}},
				},
			}}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetEventsByExecutionIDs",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetEventsByExecutionIDsResponse{Events: []*ml_metadata.Event{{
				Type:        &eventType,
				ExecutionId: &executionId,
				ArtifactId:  &artifactId,
			}}}, nil)
			mockMetadataStoreServiceClient.On(
				"GetArtifactsByID",
				mock.Anything,
				mock.Anything,
			).Return(&ml_metadata.GetArtifactsByIDResponse{Artifacts: []*ml_metadata.Artifact{{
				Id:  &artifactId,
				Uri: &artifactUri,
				Properties: map[string]*ml_metadata.Value{
					"schema_property": {Value: &ml_metadata.Value_StringValue{StringValue: "schema value"}},
					"shared":          {Value: &ml_metadata.Value_StringValue{StringValue: "schema value"}},
				},
				CustomProperties: map[string]*ml_metadata.Value{
					"display_name":  {Value: &ml_metadata.Value_StringValue{StringValue: "output"}},
					"quality_score": {Value: &ml_metadata.Value_DoubleValue{DoubleValue: 0.9}},
					"shared":        {Value: &ml_metadata.Value_StringValue{StringValue: "custom value"}},
				},
			}}}, nil)

			components, err := store.GetArtifactsForRun(context.Background(), workflowName)
			Expect(err).NotTo(HaveOccurred())
			Expect(components).To(Equal([]common.PipelineComponent{{
				Name: "component",
				ComponentArtifacts: []common.ComponentArtifact{{
					Name: "output",
					Artifacts: []common.ComponentArtifactInstance{{
						Uri: artifactUri,
						Metadata: map[string]any{
							"display_name":    "output",
							"quality_score":   0.9,
							"schema_property": "schema value",
							"shared":          "schema value",
						},
					}},
				}},
			}}))

			event, eventErr := webhook.NewResourceArtifactsEventProcessor().ToRunCompletionEvent(
				&common.RunCompletionEventData{PipelineComponents: components},
				&pipelineshub.RunConfiguration{Spec: pipelineshub.RunConfigurationSpec{
					Run: pipelineshub.RunSpec{Artifacts: []pipelineshub.OutputArtifact{{
						Name: "selected-output",
						Path: pipelineshub.ArtifactPath{
							Locator: pipelineshub.ArtifactLocator{Component: "component", Artifact: "output", Index: 0},
							Filter:  filter,
						},
					}}},
				}},
				nil,
			)
			Expect(eventErr).NotTo(HaveOccurred())
			if matches {
				Expect(event.Artifacts).To(Equal([]common.Artifact{{Name: "selected-output", Location: artifactUri}}))
			} else {
				Expect(event.Artifacts).To(BeEmpty())
			}
		},
			Entry("selects a matching display name", `display_name == "output"`, true),
			Entry("does not select a different display name", `display_name == "other"`, false),
		)
	})
})
