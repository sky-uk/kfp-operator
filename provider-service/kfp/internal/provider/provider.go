package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-openapi/runtime"
	"github.com/sky-uk/kfp-operator/pkg/common"
	"github.com/sky-uk/kfp-operator/pkg/providers/base"
	"github.com/sky-uk/kfp-operator/provider-service/base/pkg/auth"
	"github.com/sky-uk/kfp-operator/provider-service/base/pkg/label"
	"github.com/sky-uk/kfp-operator/provider-service/base/pkg/server/resource"
	"github.com/sky-uk/kfp-operator/provider-service/base/pkg/util"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/client"
	"github.com/sky-uk/kfp-operator/provider-service/kfp/internal/config"
	"google.golang.org/grpc"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/yaml"
)

type pipelineUploadService interface {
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

type pipelineService interface {
	DeletePipeline(ctx context.Context, id string) error
	DeletePipelineVersions(ctx context.Context, id string) error
	PipelineIdForDisplayName(ctx context.Context, pipelineName string) (string, error)
	PipelineVersionIdForDisplayName(ctx context.Context, versionName string, pipelineId string) (string, error)
}

type runService interface {
	CreateRun(
		ctx context.Context,
		rd base.RunDefinition,
		pipelineId string,
		pipelineVersionId string,
		experimentId string,
	) (string, error)
}

type recurringRunService interface {
	CreateRecurringRun(
		ctx context.Context,
		rsd base.RunScheduleDefinition,
		pipelineId string,
		pipelineVersionId string,
		experimentId string,
	) (string, error)
	DeleteRecurringRun(ctx context.Context, id string) error
}

type experimentService interface {
	CreateExperiment(
		ctx context.Context,
		experiment common.NamespacedName,
		description string,
	) (string, error)

	DeleteExperiment(ctx context.Context, id string) error

	ExperimentIdByDisplayName(ctx context.Context, experiment common.NamespacedName) (string, error)
}

// labelService inserts tracking labels into a compiled pipeline's parameters.
type labelService interface {
	InsertLabelsIntoParameters(
		pipeline resource.CompiledPipeline,
		labels []string,
	) (resource.CompiledPipeline, error)
}

// platformService adds the Provider's platform settings to a compiled pipeline.
type platformService interface {
	Apply(resource.CompiledPipeline) (resource.CompiledPipeline, error)
}

type KfpProvider struct {
	config                *config.Config
	pipelineUploadService pipelineUploadService
	pipelineService       pipelineService
	runService            runService
	recurringRunService   recurringRunService
	experimentService     experimentService
	labelService          labelService
	platformService       platformService
}

func NewKfpProvider(cfg *config.Config, platformSvc platformService) (*KfpProvider, error) {
	tokenSource, err := client.MultiUserTokenSource(*cfg)
	if err != nil {
		return nil, err
	}

	var authInfo runtime.ClientAuthInfoWriter
	if tokenSource != nil {
		authInfo = auth.BearerAuthInfoWriter(tokenSource)
	}

	pipelineUploadSvc, err := NewPipelineUploadService(
		cfg.Parameters.RestKfpApiUrl,
		authInfo,
	)
	if err != nil {
		return nil, err
	}

	conn, err := grpc.NewClient(
		cfg.Parameters.GrpcKfpApiAddress,
		client.GrpcDialOptions(tokenSource)...,
	)
	if err != nil {
		return nil, err
	}

	pipelineSvc, err := NewPipelineService(conn)
	if err != nil {
		return nil, err
	}

	labelGenerator := label.DefaultLabelGen{
		ProviderName: cfg.ProviderName,
	}

	runSvc, err := NewRunService(conn, labelGenerator, cfg.PipelineRootStorage)
	if err != nil {
		return nil, err
	}

	recurringRunSvc, err := NewRecurringRunService(conn, labelGenerator, cfg.PipelineRootStorage)
	if err != nil {
		return nil, err
	}

	experimentSvc, err := NewExperimentService(
		conn,
		cfg.Parameters.KfpMultiUserMode,
		cfg.ProviderName.Namespace,
	)
	if err != nil {
		return nil, err
	}

	labelSvc := NewDefaultLabelService()

	return &KfpProvider{
		config:                cfg,
		pipelineUploadService: pipelineUploadSvc,
		pipelineService:       pipelineSvc,
		runService:            runSvc,
		recurringRunService:   recurringRunSvc,
		experimentService:     experimentSvc,
		labelService:          labelSvc,
		platformService:       platformSvc,
	}, nil
}

var _ resource.Provider = &KfpProvider{}

// unwrapTFXPipeline strips the Vertex AI PipelineJob envelope that the TFX SDK
// emits, returning the nested PipelineSpec. For all other frameworks the
// compiled pipeline is returned unchanged, preserving any trailing PlatformSpec
// document.
func unwrapTFXPipeline(
	compiledPipeline resource.CompiledPipeline,
	frameworkName string,
) (resource.CompiledPipeline, error) {
	if strings.ToLower(frameworkName) != "tfx" {
		return compiledPipeline, nil
	}

	var wrapper map[string]any
	if err := yaml.Unmarshal(compiledPipeline, &wrapper); err != nil {
		return nil, fmt.Errorf("failed to unmarshal TFX pipeline spec: %w", err)
	}

	pipelineSpec, ok := wrapper["pipelineSpec"]
	if !ok {
		// No wrapper detected, return as-is (already a bare pipelineSpec)
		return compiledPipeline, nil
	}

	encoded, err := yaml.Marshal(pipelineSpec)
	if err != nil {
		return nil, fmt.Errorf("failed to encode TFX pipeline spec: %w", err)
	}
	return resource.CompiledPipeline(encoded), nil
}

func (p *KfpProvider) preparePipeline(pdw resource.PipelineDefinitionWrapper) (resource.CompiledPipeline, error) {
	compiledPipeline, err := unwrapTFXPipeline(pdw.CompiledPipeline, pdw.PipelineDefinition.Framework.Name)
	if err != nil {
		return nil, fmt.Errorf("failed to unwrap TFX pipeline spec: %w", err)
	}

	compiledPipeline, err = p.labelService.InsertLabelsIntoParameters(compiledPipeline, label.LabelKeys)
	if err != nil {
		return nil, fmt.Errorf("failed to insert labels into parameters: %w", err)
	}

	return p.platformService.Apply(compiledPipeline)
}

func (p *KfpProvider) CreatePipeline(
	ctx context.Context,
	pdw resource.PipelineDefinitionWrapper,
) (string, error) {
	pipelineName, err := util.ResourceNameFromNamespacedName(pdw.PipelineDefinition.Name)
	if err != nil {
		return "", fmt.Errorf("failed to fetch resource name %v", err)
	}

	compiledPipeline, err := p.preparePipeline(pdw)
	if err != nil {
		return "", err
	}

	log.FromContext(ctx).Info("Creating pipeline", "name", pipelineName, "spec", string(compiledPipeline))

	pipelineId, err := p.pipelineUploadService.UploadPipeline(
		ctx,
		compiledPipeline,
		pipelineName,
	)
	if err != nil {
		return "", fmt.Errorf("failed to upload pipeline %v", err)
	}
	return p.replacePipelineVersions(ctx, pipelineId, compiledPipeline, pdw.PipelineDefinition.Version)
}

func (p *KfpProvider) UpdatePipeline(
	ctx context.Context,
	pdw resource.PipelineDefinitionWrapper,
	id string,
) (string, error) {
	compiledPipeline, err := p.preparePipeline(pdw)
	if err != nil {
		return "", err
	}

	log.FromContext(ctx).Info("Updating pipeline", "name", pdw.PipelineDefinition.Name, "spec", string(compiledPipeline))

	return p.replacePipelineVersions(ctx, id, compiledPipeline, pdw.PipelineDefinition.Version)
}

func (p *KfpProvider) replacePipelineVersions(
	ctx context.Context,
	id string,
	compiledPipeline resource.CompiledPipeline,
	version string,
) (string, error) {
	if err := p.pipelineService.DeletePipelineVersions(ctx, id); err != nil {
		return "", fmt.Errorf("failed to delete pipeline versions %v", err)
	}

	if err := p.pipelineUploadService.UploadPipelineVersion(ctx, id, compiledPipeline, version); err != nil {
		return "", fmt.Errorf("failed to upload pipeline version %v", err)
	}

	return id, nil
}

func (p *KfpProvider) DeletePipeline(
	ctx context.Context,
	id string,
) error {
	if err := p.pipelineService.DeletePipelineVersions(ctx, id); err != nil {
		return err
	}

	return p.pipelineService.DeletePipeline(ctx, id)
}

func (p *KfpProvider) resolveExperimentName(
	name common.NamespacedName,
) common.NamespacedName {
	if name.Name == "" {
		return common.NamespacedName{Name: p.config.Parameters.DefaultExperiment}
	}
	return name
}

func (p *KfpProvider) CreateRun(
	ctx context.Context,
	rd base.RunDefinition,
) (string, error) {
	pipelineName, err := util.ResourceNameFromNamespacedName(rd.PipelineName)
	if err != nil {
		return "", err
	}

	pipelineId, err := p.pipelineService.PipelineIdForDisplayName(ctx, pipelineName)
	if err != nil {
		return "", err
	}

	pipelineVersionId, err := p.pipelineService.PipelineVersionIdForDisplayName(
		ctx,
		rd.PipelineVersion,
		pipelineId,
	)
	if err != nil {
		return "", err
	}

	experimentName := p.resolveExperimentName(rd.ExperimentName)
	experimentId, err := p.experimentService.ExperimentIdByDisplayName(ctx, experimentName)
	if err != nil {
		return "", err
	}

	runId, err := p.runService.CreateRun(
		ctx,
		rd,
		pipelineId,
		pipelineVersionId,
		experimentId,
	)
	if err != nil {
		return "", err
	}

	return runId, nil
}

func (*KfpProvider) DeleteRun(
	_ context.Context,
	_ string,
) error {
	return nil
}

func (p *KfpProvider) CreateRunSchedule(
	ctx context.Context,
	rsd base.RunScheduleDefinition,
) (string, error) {
	pipelineName, err := util.ResourceNameFromNamespacedName(rsd.PipelineName)
	if err != nil {
		return "", err
	}

	pipelineId, err := p.pipelineService.PipelineIdForDisplayName(ctx, pipelineName)
	if err != nil {
		return "", err
	}

	pipelineVersionId, err := p.pipelineService.PipelineVersionIdForDisplayName(
		ctx,
		rsd.PipelineVersion,
		pipelineId,
	)
	if err != nil {
		return "", err
	}

	experimentName := p.resolveExperimentName(rsd.ExperimentName)
	experimentId, err := p.experimentService.ExperimentIdByDisplayName(ctx, experimentName)
	if err != nil {
		return "", err
	}

	recurringRunId, err := p.recurringRunService.CreateRecurringRun(
		ctx,
		rsd,
		pipelineId,
		pipelineVersionId,
		experimentId,
	)
	if err != nil {
		return "", err
	}

	return recurringRunId, nil
}

func (p *KfpProvider) UpdateRunSchedule(
	ctx context.Context,
	rsd base.RunScheduleDefinition,
	id string,
) (string, error) {
	if err := p.DeleteRunSchedule(ctx, id); err != nil {
		return id, err
	}

	return p.CreateRunSchedule(ctx, rsd)
}

func (p *KfpProvider) DeleteRunSchedule(
	ctx context.Context,
	id string,
) error {
	return p.recurringRunService.DeleteRecurringRun(ctx, id)
}

func (p *KfpProvider) CreateExperiment(
	ctx context.Context,
	ed base.ExperimentDefinition,
) (string, error) {
	expId, err := p.experimentService.CreateExperiment(
		ctx,
		ed.Name,
		ed.Description,
	)
	if err != nil {
		return "", err
	}

	return expId, nil
}

func (p *KfpProvider) UpdateExperiment(
	ctx context.Context,
	ed base.ExperimentDefinition,
	id string,
) (string, error) {
	if err := p.DeleteExperiment(ctx, id); err != nil {
		return id, err
	}

	return p.CreateExperiment(ctx, ed)
}

func (p *KfpProvider) DeleteExperiment(
	ctx context.Context,
	id string,
) error {
	return p.experimentService.DeleteExperiment(ctx, id)
}
