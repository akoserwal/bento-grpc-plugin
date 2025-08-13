package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"

    pb "github.com/akoserwal/bento-grpc-plugin/pkg/pb/proto"

	"google.golang.org/grpc"
)

type server struct {
	pb.UnimplementedBentoIngressServer
	logger *log.Logger
}

func (s *server) Publish(stream pb.BentoIngress_PublishServer) error {
	var count uint64
	for {
		f, err := stream.Recv()
		if err != nil {
			break
		}
		first := 16
		if len(f.Data) < first {
			first = len(f.Data)
		}
		s.logger.Printf("Publish: bytes=%d meta=%d preview=%q", len(f.Data), len(f.Metadata), string(f.Data[:first]))
		count++
	}
	s.logger.Printf("Publish stream closed, accepted=%d", count)
	return stream.SendAndClose(&pb.PublishResponse{Accepted: count})
}

func (s *server) Subscribe(req *pb.SubscribeRequest, stream pb.BentoIngress_SubscribeServer) error {
	s.logger.Printf("Subscribe: consumer_id=%s", req.GetConsumerId())
	for i := 0; i < 3; i++ {
		msg := fmt.Sprintf("hello-%d", i)
		f := &pb.Frame{Data: []byte(msg), Metadata: map[string]string{"x": "y"}}
		if err := stream.Send(f); err != nil {
			return err
		}
		time.Sleep(150 * time.Millisecond)
	}
	s.logger.Printf("Subscribe completed")
	return nil
}

func main() {
	var addr string
	var logPath string
	flag.StringVar(&addr, "addr", ":50051", "listen address, e.g. :50051")
	flag.StringVar(&logPath, "log", "./tmp/server.log", "log file path")
	flag.Parse()

	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		log.Fatalf("mkdir tmp: %v", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		log.Fatalf("open log: %v", err)
	}
	defer logFile.Close()
	logger := log.New(io.MultiWriter(os.Stdout, logFile), "grpc-test-server ", log.LstdFlags|log.Lmicroseconds)

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer()
	pb.RegisterBentoIngressServer(srv, &server{logger: logger})
	logger.Printf("listening on %s", addr)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
