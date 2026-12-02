package main

import (
	"log"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
	pb "media-service/proto"
)

func main() {
	listener, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatal(err)
	}
	grpcServer := grpc.NewServer()
	pb.RegisterMediaServiceServer(grpcServer, newServer())
	reflection.Register(grpcServer)
	log.Println("[SERVER] Media Processing gRPC service on :50051")
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatal(err)
	}
}
