package server

import (
	"context"

	"picotera/pkg/contract"
	"picotera/pkg/logx"

	"github.com/danielgtaylor/huma/v2"
	"github.com/sirupsen/logrus"
)

func (s *Server) handleMatchModelMetadata(ctx context.Context, input *contract.MatchModelMetadataRequest) (*contract.MatchModelMetadataResponse, error) {
	if input.Body.TargetModel == "" {
		return nil, huma.Error400BadRequest("targetModel is required")
	}

	resp := &contract.MatchModelMetadataResponse{}
	resp.Body.Candidates = s.modelMeta.Match(input.Body.TargetModel, 8)
	return resp, nil
}

func (s *Server) handleRefreshModelMetadata(ctx context.Context, _ *struct{}) (*contract.RefreshModelMetadataResponse, error) {
	res, err := s.modelMeta.Refresh(ctx)
	if err != nil {
		return nil, huma.Error502BadGateway("failed to refresh model metadata catalog", err)
	}
	logx.WithContext(ctx).WithFields(logrus.Fields{
		"url":         res.URL,
		"generatedAt": res.GeneratedAt,
	}).Info("model metadata catalog refreshed")

	resp := &contract.RefreshModelMetadataResponse{}
	resp.Body.SourceURL = res.URL
	resp.Body.GeneratedAt = res.GeneratedAt
	return resp, nil
}

// refreshModelMetadataAtStartup replaces the embedded model metadata catalog
// with the online one in the background, so a slow or unreachable source never
// delays startup.
func (s *Server) refreshModelMetadataAtStartup(ctx context.Context) {
	ctx = context.WithoutCancel(ctx)
	res, err := s.modelMeta.Refresh(ctx)
	if err != nil {
		logx.WithContext(ctx).WithError(err).Warn("failed to fetch online model metadata catalog, keeping the embedded one")
		return
	}
	logx.WithContext(ctx).WithFields(logrus.Fields{
		"url":         res.URL,
		"generatedAt": res.GeneratedAt,
	}).Info("online model metadata catalog loaded")
}
