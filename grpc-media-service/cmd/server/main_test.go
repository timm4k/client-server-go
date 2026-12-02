package main

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	pb "media-service/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func testClient(t *testing.T) (pb.MediaServiceClient, *server) {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	implementation := newServer()
	implementation.stepDelay = 10 * time.Millisecond
	service := grpc.NewServer()
	pb.RegisterMediaServiceServer(service, implementation)
	go service.Serve(listener)
	t.Cleanup(func() {
		service.Stop()
		listener.Close()
	})
	conn, err := grpc.NewClient("passthrough:///test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return pb.NewMediaServiceClient(conn), implementation
}

func submit(t *testing.T, client pb.MediaServiceClient, ctx context.Context) string {
	t.Helper()
	response, err := client.SubmitJob(ctx, &pb.ProcessMediaRequest{
		ClientId:     "test-client",
		Filename:     "video.mov",
		TargetFormat: pb.MediaFormat_MEDIA_FORMAT_MP4,
		QualityLevel: 85,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.GetStatus() != "QUEUED" || response.GetJobId() == "" || response.GetCreatedAt() == 0 {
		t.Fatal(response)
	}
	return response.GetJobId()
}

func TestProcessing(t *testing.T) {
	client, _ := testClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id := submit(t, client, ctx)
	req := &pb.GetJobStatusRequest{JobId: id}
	initial, err := client.GetJobStatus(ctx, req)
	if err != nil || initial.GetStatus() != "QUEUED" {
		t.Fatalf("initial=%v error=%v", initial, err)
	}
	stream, err := client.TrackProgress(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	for _, percent := range []int32{25, 50, 75, 100} {
		update, err := stream.Recv()
		if err != nil {
			t.Fatal(err)
		}
		if update.GetProgressPercent() != percent || update.GetIsCompleted() != (percent == 100) {
			t.Fatal(update)
		}
	}
	if _, err := stream.Recv(); err != io.EOF {
		t.Fatalf("expected EOF: %v", err)
	}
	final, err := client.GetJobStatus(ctx, req)
	if err != nil || final.GetStatus() != "COMPLETED" || final.GetProgressPercent() != 100 || final.GetCompletedAt() == 0 {
		t.Fatalf("final=%v error=%v", final, err)
	}
}

func TestInvalidAndUnknownJobs(t *testing.T) {
	client, _ := testClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := client.SubmitJob(ctx, &pb.ProcessMediaRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	req := &pb.GetJobStatusRequest{JobId: "missing"}
	if _, err := client.GetJobStatus(ctx, req); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	stream, err := client.TrackProgress(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
}

func TestCancelAndResume(t *testing.T) {
	client, implementation := testClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id := submit(t, client, ctx)
	req := &pb.GetJobStatusRequest{JobId: id}
	streamCtx, stop := context.WithCancel(ctx)
	defer stop()
	stream, err := client.TrackProgress(streamCtx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatal(err)
	}
	stop()
	for {
		implementation.mu.RLock()
		tracking := implementation.jobs[id].tracking
		implementation.mu.RUnlock()
		if !tracking {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("processing did not stop")
		case <-time.After(time.Millisecond):
		}
	}
	resumed, err := client.TrackProgress(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	for {
		_, err := resumed.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	final, err := client.GetJobStatus(ctx, req)
	if err != nil || final.GetStatus() != "COMPLETED" {
		t.Fatalf("final=%v error=%v", final, err)
	}
}

func TestValidation(t *testing.T) {
	client, _ := testClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cases := []struct {
		name     string
		clientID string
		filename string
		format   pb.MediaFormat
		quality  int32
		expected codes.Code
	}{
		{"minimum quality", "client", "file.png", pb.MediaFormat_MEDIA_FORMAT_PNG, 1, codes.OK},
		{"maximum quality", "client", "file.png", pb.MediaFormat_MEDIA_FORMAT_JPEG, 100, codes.OK},
		{"missing client", " ", "file.png", pb.MediaFormat_MEDIA_FORMAT_PNG, 50, codes.InvalidArgument},
		{"missing filename", "client", " ", pb.MediaFormat_MEDIA_FORMAT_PNG, 50, codes.InvalidArgument},
		{"unspecified format", "client", "file.png", pb.MediaFormat_MEDIA_FORMAT_UNSPECIFIED, 50, codes.InvalidArgument},
		{"unknown format", "client", "file.png", pb.MediaFormat(999), 50, codes.InvalidArgument},
		{"quality below limit", "client", "file.png", pb.MediaFormat_MEDIA_FORMAT_PNG, 0, codes.InvalidArgument},
		{"quality above limit", "client", "file.png", pb.MediaFormat_MEDIA_FORMAT_PNG, 101, codes.InvalidArgument},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			_, err := client.SubmitJob(ctx, &pb.ProcessMediaRequest{
				ClientId:     item.clientID,
				Filename:     item.filename,
				TargetFormat: item.format,
				QualityLevel: item.quality,
			})
			if status.Code(err) != item.expected {
				t.Fatalf("expected %v, got %v", item.expected, err)
			}
		})
	}
}

func TestConcurrentTrackingAndCompletedReplay(t *testing.T) {
	client, implementation := testClient(t)
	implementation.stepDelay = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id := submit(t, client, ctx)
	req := &pb.GetJobStatusRequest{JobId: id}
	first, err := client.TrackProgress(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Recv(); err != nil {
		t.Fatal(err)
	}
	second, err := client.TrackProgress(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Recv(); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected FailedPrecondition: %v", err)
	}
	for {
		_, err := first.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	replay, err := client.TrackProgress(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	update, err := replay.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if !update.GetIsCompleted() || update.GetProgressPercent() != 100 {
		t.Fatal(update)
	}
	if _, err := replay.Recv(); err != io.EOF {
		t.Fatalf("expected EOF: %v", err)
	}
}
