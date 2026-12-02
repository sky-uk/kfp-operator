package provider

import (
	"context"
	"fmt"

	"github.com/kubeflow/pipelines/backend/api/v2beta1/go_client"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/util"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type PipelineService interface {
	DeletePipeline(ctx context.Context, id string) error
	DeletePipelineVersions(ctx context.Context, id string) error
	PipelineIdForDisplayName(ctx context.Context, pipelineName string) (string, error)
	PipelineVersionIdForDisplayName(ctx context.Context, versionName string, pipelineId string) (string, error)
}

type pipelineServiceClient interface {
	DeletePipeline(
		ctx context.Context,
		in *go_client.DeletePipelineRequest,
		opts ...grpc.CallOption,
	) (*emptypb.Empty, error)

	ListPipelines(
		ctx context.Context,
		in *go_client.ListPipelinesRequest,
		opts ...grpc.CallOption,
	) (*go_client.ListPipelinesResponse, error)

	ListPipelineVersions(
		ctx context.Context,
		in *go_client.ListPipelineVersionsRequest,
		opts ...grpc.CallOption,
	) (*go_client.ListPipelineVersionsResponse, error)

	DeletePipelineVersion(
		ctx context.Context,
		in *go_client.DeletePipelineVersionRequest,
		opts ...grpc.CallOption,
	) (*emptypb.Empty, error)
}

type DefaultPipelineService struct {
	client pipelineServiceClient
}

func NewPipelineService(
	conn *grpc.ClientConn,
) (PipelineService, error) {
	if conn == nil {
		return nil, fmt.Errorf(
			"no gRPC connection was provided to start pipeline service",
		)
	}

	return &DefaultPipelineService{
		client: go_client.NewPipelineServiceClient(conn),
	}, nil
}

// DeletePipeline deletes a pipeline by pipeline id. Does not error if there is
// no such pipeline id.
// Errors if there are pipeline versions for the id. Users should delete all
// pipeline versions first if they wish to successfully delete the pipeline.
func (ps *DefaultPipelineService) DeletePipeline(ctx context.Context, id string) error {
	// The underlying client can only delete an empty pipeline and errors if there
	// are any pipeline versions, therefore versions are cleaned up first.
	if _, err := ps.client.DeletePipeline(
		ctx,
		&go_client.DeletePipelineRequest{PipelineId: id},
	); err != nil {
		st, ok := status.FromError(err)
		if ok {
			// is a gRPC error
			switch st.Code() {
			case codes.NotFound:
				return nil
			default:
				return err
			}
		}
		return err
	}

	return nil
}

// DeletePipelineVersions deletes all pipeline versions for a given pipeline id.
func (ps *DefaultPipelineService) DeletePipelineVersions(
	ctx context.Context,
	id string,
) error {
	vers, err := ps.client.ListPipelineVersions(
		ctx,
		&go_client.ListPipelineVersionsRequest{PipelineId: id},
	)
	if err != nil {
		return err
	}

	for _, pipelineVersion := range vers.PipelineVersions {
		if _, err := ps.client.DeletePipelineVersion(
			ctx,
			&go_client.DeletePipelineVersionRequest{
				PipelineId:        id,
				PipelineVersionId: pipelineVersion.PipelineVersionId,
			},
		); err != nil {
			return err
		}
	}

	return nil
}

// PipelineIdForDisplayName gets the pipeline id corresponding to the pipeline name.
// Expects to find exactly one such pipeline.
func (ps *DefaultPipelineService) PipelineIdForDisplayName(
	ctx context.Context,
	pipelineName string,
) (string, error) {
	res, err := ps.client.ListPipelines(
		ctx,
		&go_client.ListPipelinesRequest{
			Filter: util.ByDisplayNameFilter(pipelineName),
		},
	)
	if err != nil {
		return "", err
	}
	pipelineCount := len(res.Pipelines)
	if pipelineCount != 1 {
		return "", fmt.Errorf(
			"found %d pipelines for %s, expected exactly one",
			pipelineCount,
			pipelineName,
		)
	}

	return res.Pipelines[0].PipelineId, nil
}

// PipelineVersionIdForDisplayName gets the pipeline version corresponding to the
// pipeline id. Expects to find exactly one such pipeline.
func (ps *DefaultPipelineService) PipelineVersionIdForDisplayName(
	ctx context.Context,
	versionName string,
	pipelineId string,
) (string, error) {
	res, err := ps.client.ListPipelineVersions(
		ctx,
		&go_client.ListPipelineVersionsRequest{
			PipelineId: pipelineId,
			Filter:     util.ByDisplayNameFilter(versionName),
		},
	)
	if err != nil {
		return "", err
	}

	pipelineVersionCount := len(res.PipelineVersions)
	if pipelineVersionCount != 1 {
		return "", fmt.Errorf(
			"found %d pipeline versions, expected exactly one",
			pipelineVersionCount,
		)
	}
	return res.PipelineVersions[0].PipelineVersionId, nil
}
