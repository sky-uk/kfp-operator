package provider

import (
	"bytes"
	"context"
	"net/url"

	"github.com/go-openapi/runtime"
	"github.com/go-openapi/strfmt"
	"github.com/kubeflow/pipelines/backend/api/v2beta1/go_http_client/pipeline_upload_client"
	"github.com/kubeflow/pipelines/backend/api/v2beta1/go_http_client/pipeline_upload_client/pipeline_upload_service"
)

type PipelineUploadService interface {
	UploadPipeline(
		ctx context.Context,
		content []byte,
		pipelineName string,
	) (string, error)

	UploadPipelineVersion(
		ctx context.Context,
		id string,
		content []byte,
		version string,
	) error
}

type pipelineUploadClient interface {
	UploadPipeline(
		params *pipeline_upload_service.UploadPipelineParams,
		authInfo runtime.ClientAuthInfoWriter,
		o ...pipeline_upload_service.ClientOption,
	) (*pipeline_upload_service.UploadPipelineOK, error)

	UploadPipelineVersion(
		params *pipeline_upload_service.UploadPipelineVersionParams,
		authInfo runtime.ClientAuthInfoWriter,
		o ...pipeline_upload_service.ClientOption,
	) (*pipeline_upload_service.UploadPipelineVersionOK, error)
}

type DefaultPipelineUploadService struct {
	// There is no gRPC client equivalent to the http client. The gRPC pipeline
	// service has similar methods (CreatePipeline, CreatePipelineVersion), but
	// require a URL to an already uploaded file rather than actually uploading
	// a file for the user.
	pipelineUploadService pipelineUploadClient
	// authInfo attaches the bearer token to upload requests, or is nil to
	// send no credentials.
	authInfo runtime.ClientAuthInfoWriter
}

const uploadPipelineFilePath string = "resource.yaml"

func NewPipelineUploadService(
	restKfpApiUrl string,
	authInfo runtime.ClientAuthInfoWriter,
) (*DefaultPipelineUploadService, error) {
	apiUrl, err := url.Parse(restKfpApiUrl)
	if err != nil {
		return nil, err
	}

	pipelineUploadService := pipeline_upload_client.NewHTTPClientWithConfig(
		strfmt.NewFormats(),
		&pipeline_upload_client.TransportConfig{
			Host:     apiUrl.Host,
			Schemes:  []string{apiUrl.Scheme},
			BasePath: apiUrl.Path,
		},
	).PipelineUploadService

	return &DefaultPipelineUploadService{
		pipelineUploadService: pipelineUploadService,
		authInfo:              authInfo,
	}, nil
}

// UploadPipeline uploads the compiled pipeline content and returns the upload
// result payload ID - which represents the generated pipeline id.
// A default pipeline version is created with name set to the pipeline displayName.
// pipelineFilePath file extension and content data type must align and be
// recognized by pipeline_upload_service.
func (us *DefaultPipelineUploadService) UploadPipeline(
	ctx context.Context,
	content []byte,
	pipelineName string,
) (string, error) {
	reader := bytes.NewReader(content)
	uploadFile := runtime.NamedReader(uploadPipelineFilePath, reader)
	result, err := us.pipelineUploadService.UploadPipeline(
		&pipeline_upload_service.UploadPipelineParams{
			Name:       &pipelineName,
			Uploadfile: uploadFile,
			Context:    ctx,
		},
		us.authInfo,
	)
	if err != nil {
		return "", err
	}

	return result.Payload.PipelineID, nil
}

// UploadPipelineVersion uploads the compiled pipeline content, appends the new
// version of an existing pipeline id.
// pipelineFilePath file extension and content data type must align and be
// recognized by pipeline_upload_service.
func (us *DefaultPipelineUploadService) UploadPipelineVersion(
	ctx context.Context,
	id string,
	content []byte,
	version string,
) error {
	reader := bytes.NewReader(content)
	uploadFile := runtime.NamedReader(uploadPipelineFilePath, reader)
	_, err := us.pipelineUploadService.UploadPipelineVersion(
		&pipeline_upload_service.UploadPipelineVersionParams{
			Name:       &version,
			Pipelineid: &id,
			Uploadfile: uploadFile,
			Context:    ctx,
		},
		us.authInfo,
	)
	if err != nil {
		return err
	}

	return nil
}
