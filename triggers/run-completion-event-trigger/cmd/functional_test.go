//go:build functional

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"testing"
	"time"

	"github.com/sky-uk/kfp-operator/pkg/common"
	"github.com/sky-uk/kfp-operator/triggers/run-completion-event-trigger/internal/publisher"

	"google.golang.org/grpc/credentials/insecure"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/sky-uk/kfp-operator/triggers/run-completion-event-trigger/internal/converters"
	pb "github.com/sky-uk/kfp-operator/triggers/run-completion-event-trigger/proto"
	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/nats-io/nats.go"
)

func TestRunCompletionEventTriggerFunctional(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Run Completion Event Trigger Functional Test Suite")
}

var _ = Context("RunCompletionEventTriggerService", Ordered, func() {

	var grpcConn *grpc.ClientConn
	var healthClient healthpb.HealthClient
	var grpcClient pb.RunCompletionEventTriggerClient

	var natsConn *nats.Conn
	var natsSubscription *nats.Subscription

	BeforeAll(
		func() {
			grpcConn, err := grpc.NewClient(
				"localhost:50051",
				grpc.WithTransportCredentials(insecure.NewCredentials()),
			)
			if err != nil {
				log.Fatalf("Failed to connect to gRPC server: %v", err)
			}

			healthClient = healthpb.NewHealthClient(grpcConn)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
			defer cancel()

			Eventually(
				func() (healthpb.HealthCheckResponse_ServingStatus, error) {
					healthResponse, err := healthClient.Check(
						ctx,
						&healthpb.HealthCheckRequest{Service: "liveness"},
					)
					return healthResponse.GetStatus(), err
				},
			).Should(Equal(healthpb.HealthCheckResponse_SERVING))

			grpcClient = pb.NewRunCompletionEventTriggerClient(grpcConn)

			natsConn, err = nats.Connect(nats.DefaultURL)
			if err != nil {
				log.Fatalf("Failed to connect to gRPC server: %v", err)
			}

			natsSubscription, err = natsConn.SubscribeSync("events")
			if err != nil {
				log.Fatalf("Failed to connect to gRPC server: %v", err)
			}
		})

	AfterAll(func() {
		if grpcConn != nil {
			if err := grpcConn.Close(); err != nil {
				log.Fatalf("Failed to close gRPC connection: %v", err)
			}
		}
		if natsConn != nil {
			natsConn.Close()
		}
	})

	When("the service has not processed any events", func() {
		It("exports a zero-valued successful event counter", func() {
			Eventually(getMetrics, 5*time.Second).Should(ContainSubstring(
				`grpc_server_handled_total{grpc_code="OK",grpc_method="ProcessEventFeed",grpc_service="run_completion_event_trigger.RunCompletionEventTrigger",grpc_type="unary"} 0`,
			))
		})
	})

	When("the Run Completion Event Trigger Service is called with a valid request", func() {
		It("returns empty and NATS receives an event", func() {

			runCompletionEvent := &pb.RunCompletionEvent{
				PipelineName:         "some-pipeline-name",
				Provider:             "some-provider",
				RunConfigurationName: "some-run-configuration-name",
				RunId:                "some-run-id",
				RunName:              "some-run-name",
				Status:               pb.Status_SUCCEEDED,
				Artifacts: []*pb.Artifact{
					{
						Location: "gs://my-bucket/model-1",
						Name:     "model-1",
					},
					{
						Location: "gs://my-bucket/model-2",
						Name:     "model-2",
					},
				},
			}

			ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
			defer cancel()

			result, err := grpcClient.ProcessEventFeed(ctx, runCompletionEvent)
			Expect(err).ToNot(HaveOccurred())
			Expect(result).ToNot(BeNil())

			latestRunCompletionEventFromNats, err := getLatestMessageFromNats(natsSubscription)
			Expect(err).ToNot(HaveOccurred())

			expectedRunCompletionEvent, err := converters.ProtoRunCompletionToCommon(runCompletionEvent)
			Expect(err).ToNot(HaveOccurred())

			Expect(latestRunCompletionEventFromNats).To(Equal(&expectedRunCompletionEvent))
			Eventually(getMetrics, 5*time.Second).Should(ContainSubstring(
				`grpc_server_handled_total{grpc_code="OK",grpc_method="ProcessEventFeed",grpc_service="run_completion_event_trigger.RunCompletionEventTrigger",grpc_type="unary"} 1`,
			))
		})
	})
})

func getMetrics() (string, error) {
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get("http://localhost:8081/metrics")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("metrics endpoint returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	return string(body), err
}

func getLatestMessageFromNats(natsSubscription *nats.Subscription) (*common.RunCompletionEvent, error) {
	GinkgoHelper()
	msg, err := natsSubscription.NextMsg(5 * time.Second)
	Expect(err).ToNot(HaveOccurred())

	latestRunCompletionEventWrapped := &publisher.DataWrapper{}
	if err = json.Unmarshal(msg.Data, latestRunCompletionEventWrapped); err != nil {
		return nil, err
	}
	fmt.Printf("failed: %v", err)
	return &latestRunCompletionEventWrapped.Data, nil
}
