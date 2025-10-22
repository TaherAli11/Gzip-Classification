package main

import (
	"context"
	"encoding/gob"
	"fmt"
	"log"
	"net"
	"net/rpc"
	"os"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	// Import the generated gRPC code
	"worker/Proto"
)

// ClassificationDetails holds classification results
type ClassificationDetails struct {
	OriginalText     string `json:"original_text"`
	ClassifiedTopic  string `json:"classified_topic"`
	ClassIndex       int32  `json:"class_index"`
	ProcessingTime   string `json:"processing_time"`
	NeighborsChecked int32  `json:"neighbors_checked"`
}

// WorkResponse represents the response from worker
type WorkResponse struct {
	ID       string                `json:"ID"`
	Result   string                `json:"Result"`
	WorkerID string                `json:"WorkerID"`
	Details  ClassificationDetails `json:"Details,omitempty"`
}

// WorkerRegistration represents worker registration info
type WorkerRegistration struct {
	WorkerID string
	Address  string
}

// WorkerNode represents a worker node with gRPC integration
type WorkerNode struct {
	ID             string
	Address        string
	Busy           bool
	PythonGRPCAddr string
	GRPCClient     classificationpb.ClassificationClient
	GRPCConn       *grpc.ClientConn
	mu             sync.RWMutex
}
type WorkRequest struct {
	ID      string `json:"id"`
	Payload string `json:"payload"`
}

// ProcessWork handles the actual work processing by calling Python gRPC service
func (wn *WorkerNode) ProcessWork(req WorkRequest, response *WorkResponse) error {
	wn.mu.Lock()
	wn.Busy = true
	wn.mu.Unlock()

	defer func() {
		wn.mu.Lock()
		wn.Busy = false
		wn.mu.Unlock()
	}()

	fmt.Printf("Worker %s processing request with gRPC: %s\n", wn.ID, req.ID)

	// Create gRPC request
	grpcReq := &classificationpb.ClassificationRequest{
		Text:      req.Payload,
		RequestId: req.ID,
	}

	// Call Python gRPC service with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	grpcResp, err := wn.GRPCClient.ClassifyText(ctx, grpcReq)
	if err != nil {
		return fmt.Errorf("gRPC call failed: %v", err)
	}

	// Check for error in response
	if grpcResp.Error != "" {
		return fmt.Errorf("python service error: %s", grpcResp.Error)
	}

	// Create response
	*response = WorkResponse{
		ID:       req.ID,
		Result:   fmt.Sprintf("Classified as '%s' (Class %d)", grpcResp.ClassifiedTopic, grpcResp.ClassIndex),
		WorkerID: wn.ID,
		Details: ClassificationDetails{
			grpcResp.OriginalText,
			grpcResp.ClassifiedTopic,
			grpcResp.ClassIndex,
			grpcResp.ProcessingTime,
			grpcResp.NeighborsChecked,
		},
	}

	return nil
}

// CheckPythonHealth checks if Python gRPC service is healthy
func (wn *WorkerNode) CheckPythonHealth() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := wn.GRPCClient.HealthCheck(ctx, &classificationpb.HealthRequest{})
	return err == nil
}

// ConnectToPythonService establishes gRPC connection to Python service
func (wn *WorkerNode) ConnectToPythonService() error {
	conn, err := grpc.Dial(wn.PythonGRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
		grpc.WithTimeout(10*time.Second),
	)
	if err != nil {
		return fmt.Errorf("failed to connect to Python gRPC service: %v", err)
	}

	wn.GRPCConn = conn
	wn.GRPCClient = classificationpb.NewClassificationClient(conn)
	return nil
}

// CloseConnection closes gRPC connection
func (wn *WorkerNode) CloseConnection() error {
	if wn.GRPCConn != nil {
		return wn.GRPCConn.Close()
	}
	return nil
}

// RegisterWithLoadBalancer registers this worker with the load balancer
func (wn *WorkerNode) RegisterWithLoadBalancer(lbAddress string) error {
	client, err := rpc.DialHTTP("tcp", lbAddress)
	if err != nil {
		return err
	}
	defer client.Close()

	registration := WorkerRegistration{
		WorkerID: wn.ID,
		Address:  wn.Address,
	}

	var reply bool
	err = client.Call("LoadBalancer.RegisterWorker", registration, &reply)
	if err != nil {
		return err
	}

	// Start heartbeat to update status
	go wn.heartbeat(lbAddress)

	return nil
}

// heartbeat periodically updates the load balancer with current status
func (wn *WorkerNode) heartbeat(lbAddress string) {
	for {
		time.Sleep(1 * time.Second)

		client, err := rpc.DialHTTP("tcp", lbAddress)
		if err != nil {
			fmt.Printf("Worker %s failed to connect to LB: %v\n", wn.ID, err)
			continue
		}

		var reply bool
		wn.mu.RLock()
		busy := wn.Busy
		wn.mu.RUnlock()

		status := struct {
			WorkerID string
			Busy     bool
		}{
			WorkerID: wn.ID,
			Busy:     busy,
		}

		err = client.Call("LoadBalancer.UpdateWorkerStatus", status, &reply)
		if err != nil {
			fmt.Printf("Worker %s failed to update status: %v\n", wn.ID, err)
		}
		client.Close()
	}
}

func init() {
	gob.Register(WorkRequest{})
	gob.Register(WorkResponse{})
	gob.Register(ClassificationDetails{})
	gob.Register(map[string]interface{}{})
	gob.Register(map[string]string{})
}

func main() {
	if len(os.Args) < 4 {
		fmt.Println("Usage: worker <worker-id> <worker-port> <python-grpc-addr>")
		fmt.Println("Example: worker worker1 9091 localhost:50051")
		return
	}

	workerID := os.Args[1]
	workerPort := os.Args[2]
	pythonGRPCAddr := os.Args[3]

	worker := &WorkerNode{
		ID:             workerID,
		Address:        fmt.Sprintf("localhost:%s", workerPort),
		Busy:           false,
		PythonGRPCAddr: pythonGRPCAddr,
	}

	// Connect to Python gRPC service
	fmt.Printf("Connecting to Python gRPC service at %s...\n", pythonGRPCAddr)
	if err := worker.ConnectToPythonService(); err != nil {
		log.Fatal("Failed to connect to Python gRPC service:", err)
	}
	defer worker.CloseConnection()

	// Check Python service health
	if !worker.CheckPythonHealth() {
		log.Fatalf("Python gRPC service at %s is not healthy", pythonGRPCAddr)
	}
	fmt.Printf("Python gRPC service at %s is healthy\n", pythonGRPCAddr)

	// Register RPC methods
	rpc.RegisterName("WorkerNode", worker)

	// Start worker RPC server
	go func() {
		fmt.Printf("Worker %s starting on %s\n", workerID, worker.Address)
		listener, err := net.Listen("tcp", worker.Address)
		if err != nil {
			log.Fatal("Listen error:", err)
		}

		for {
			conn, err := listener.Accept()
			if err != nil {
				fmt.Printf("Worker %s accept error: %v\n", workerID, err)
				continue
			}
			go rpc.ServeConn(conn)
		}
	}()

	// Register with load balancer
	time.Sleep(1 * time.Second)
	err := worker.RegisterWithLoadBalancer("localhost:8060")
	if err != nil {
		log.Fatal("Failed to register with load balancer:", err)
	}

	fmt.Printf("Worker %s registered with load balancer\n", workerID)

	// Keep the worker running
	select {}
}
