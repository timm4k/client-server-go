package main

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "media-service/proto"
)

type job struct {
	status      string
	progress    int32
	completedAt int64
	tracking    bool
}

type server struct {
	pb.UnimplementedMediaServiceServer
	mu        sync.RWMutex
	jobs      map[string]*job
	stepDelay time.Duration
}

func newServer() *server {
	return &server{
		jobs:      make(map[string]*job),
		stepDelay: time.Second,
	}
}

func (s *server) SubmitJob(ctx context.Context, req *pb.ProcessMediaRequest) (*pb.JobResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	if strings.TrimSpace(req.GetClientId()) == "" || strings.TrimSpace(req.GetFilename()) == "" {
		return nil, status.Error(codes.InvalidArgument, "client_id and filename are required")
	}
	if req.GetTargetFormat() < pb.MediaFormat_MEDIA_FORMAT_PNG || req.GetTargetFormat() > pb.MediaFormat_MEDIA_FORMAT_MP4 {
		return nil, status.Error(codes.InvalidArgument, "target_format must be PNG, JPEG, WEBP or MP4")
	}
	if req.GetQualityLevel() < 1 || req.GetQualityLevel() > 100 {
		return nil, status.Error(codes.InvalidArgument, "quality_level must be between 1 and 100")
	}
	id := uuid.NewString()
	createdAt := time.Now().Unix()
	s.mu.Lock()
	s.jobs[id] = &job{status: "QUEUED"}
	s.mu.Unlock()
	log.Printf("[STORAGE] Job registered: ID=%s Filename=%s Status=QUEUED", id, req.GetFilename())
	return &pb.JobResponse{
		JobId:     id,
		Status:    "QUEUED",
		CreatedAt: createdAt,
	}, nil
}

func (s *server) GetJobStatus(ctx context.Context, req *pb.GetJobStatusRequest) (*pb.JobStatusResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[req.GetJobId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "job %q not found", req.GetJobId())
	}
	return &pb.JobStatusResponse{
		JobId:           req.GetJobId(),
		Status:          j.status,
		ProgressPercent: j.progress,
		CompletedAt:     j.completedAt,
	}, nil
}

func (s *server) TrackProgress(req *pb.GetJobStatusRequest, stream pb.MediaService_TrackProgressServer) error {
	if err := stream.Context().Err(); err != nil {
		return status.FromContextError(err).Err()
	}
	id := req.GetJobId()
	s.mu.Lock()
	j, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		return status.Errorf(codes.NotFound, "job %q not found", id)
	}
	if j.tracking {
		s.mu.Unlock()
		return status.Error(codes.FailedPrecondition, "job is already being tracked")
	}
	if j.status == "COMPLETED" {
		s.mu.Unlock()
		return stream.Send(&pb.ProgressUpdate{
			JobId:           id,
			CurrentStage:    "Processing completed",
			ProgressPercent: 100,
			IsCompleted:     true,
		})
	}
	j.tracking = true
	j.status = "PROCESSING"
	start := j.progress
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		j.tracking = false
		if j.status != "COMPLETED" {
			j.status = "CANCELED"
		}
		s.mu.Unlock()
	}()
	stages := []string{
		"Reading headers",
		"Transcoding media stream",
		"Optimizing size",
		"Processing completed",
	}
	ticker := time.NewTicker(s.stepDelay)
	defer ticker.Stop()
	for i, stage := range stages {
		percent := int32((i + 1) * 25)
		if percent <= start {
			continue
		}
		select {
		case <-stream.Context().Done():
			log.Printf("[STREAM] JobID=%s tracking canceled", id)
			return status.FromContextError(stream.Context().Err()).Err()
		case <-ticker.C:
		}
		if err := stream.Context().Err(); err != nil {
			return status.FromContextError(err).Err()
		}
		s.mu.Lock()
		j.progress = percent
		if percent == 100 {
			j.status = "COMPLETED"
			j.completedAt = time.Now().Unix()
		}
		s.mu.Unlock()
		if err := stream.Send(&pb.ProgressUpdate{
			JobId:           id,
			CurrentStage:    stage,
			ProgressPercent: percent,
			IsCompleted:     percent == 100,
		}); err != nil {
			return err
		}
		log.Printf("[STREAM] JobID=%s Stage=%s Progress=%d%%", id, stage, percent)
	}
	return nil
}
