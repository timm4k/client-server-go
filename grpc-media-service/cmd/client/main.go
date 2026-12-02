package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"time"

	pb "media-service/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func run() error {
	conn, err := grpc.NewClient(
		"localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return err
	}
	defer conn.Close()
	client := pb.NewMediaServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	response, err := client.SubmitJob(ctx, &pb.ProcessMediaRequest{
		ClientId:     "console-client",
		Filename:     "input_video.mov",
		TargetFormat: pb.MediaFormat_MEDIA_FORMAT_MP4,
		QualityLevel: 85,
	})
	if err != nil {
		return err
	}
	log.Printf("Job ID: %s | Initial status: %s | Created: %s", response.GetJobId(), response.GetStatus(), time.Unix(response.GetCreatedAt(), 0).Format(time.RFC3339))
	request := &pb.GetJobStatusRequest{JobId: response.GetJobId()}
	stream, err := client.TrackProgress(ctx, request)
	if err != nil {
		return err
	}
	for {
		update, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		log.Printf("[%d%%] %s | completed=%t", update.GetProgressPercent(), update.GetCurrentStage(), update.GetIsCompleted())
	}
	final, err := client.GetJobStatus(ctx, request)
	if err != nil {
		return err
	}
	if final.GetStatus() != "COMPLETED" || final.GetProgressPercent() != 100 || final.GetCompletedAt() == 0 {
		return fmt.Errorf("unexpected final state: %s (%d%%)", final.GetStatus(), final.GetProgressPercent())
	}
	log.Printf("Final status: %s | Progress: %d%% | Completed: %s", final.GetStatus(), final.GetProgressPercent(), time.Unix(final.GetCompletedAt(), 0).Format(time.RFC3339))
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
