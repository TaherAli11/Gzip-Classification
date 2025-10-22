package main

import (
	"encoding/gob"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/rpc"
	"sync"
)

// WorkerRegistration represents worker registration info
type WorkerRegistration struct {
	WorkerID string
	Address  string
}

// Worker represents a worker node
type Worker struct {
	ID      string
	Address string
	Busy    bool
	mu      sync.RWMutex
}

// WorkRequest represents a job request
type WorkRequest struct {
	ID      string `json:"id"`
	Payload string `json:"payload"`
}

// // WorkResponse represents the response from worker
// type WorkResponse struct {
// 	ID       string
// 	Result   string
// 	WorkerID string
// }

// LoadBalancer manages worker nodes
type LoadBalancer struct {
	workers map[string]*Worker
	mu      sync.RWMutex
}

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

// RegisterWorker adds a new worker to the load balancer
func (lb *LoadBalancer) RegisterWorker(registration WorkerRegistration, reply *bool) error {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	lb.workers[registration.WorkerID] = &Worker{
		ID:      registration.WorkerID,
		Address: registration.Address,
		Busy:    false,
	}

	fmt.Printf("Worker registered: %s at %s\n", registration.WorkerID, registration.Address)
	*reply = true
	return nil
}

// UpdateWorkerStatus updates the busy status of a worker
func (lb *LoadBalancer) UpdateWorkerStatus(status struct {
	WorkerID string
	Busy     bool
}, reply *bool) error {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	if worker, exists := lb.workers[status.WorkerID]; exists {
		worker.mu.Lock()
		worker.Busy = status.Busy
		worker.mu.Unlock()
		fmt.Printf("Worker %s status updated: busy=%t\n", status.WorkerID, status.Busy)
	}

	*reply = true
	return nil
}

// GetAvailableWorker finds a non-busy worker
func (lb *LoadBalancer) GetAvailableWorker(empty struct{}, workerAddr *string) error {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	// Simple round-robin with busy check
	for _, worker := range lb.workers {
		worker.mu.RLock()
		if !worker.Busy {
			*workerAddr = worker.Address
			worker.mu.RUnlock()
			return nil
		}
		worker.mu.RUnlock()
	}

	return fmt.Errorf("no available workers")
}

// ProcessRequest handles incoming requests and routes to workers
func (lb *LoadBalancer) ProcessRequestd(w http.ResponseWriter, r *http.Request) {
	// Enable CORS
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	// w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Content-Type", "application/json")

	// Handle preflight OPTIONS request
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return

	}

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req WorkRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()
	fmt.Print("sssssssssssssssssssssssss")
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		log.Printf("Error reading request body: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	defer r.Body.Close() // Important: Close the request body after reading

	// Print the raw body content
	fmt.Printf("Received request body:\n%s\n", string(bodyBytes))

	// Get available worker
	var workerAddr string
	if err := lb.GetAvailableWorker(struct{}{}, &workerAddr); err != nil {
		http.Error(w, "No workers available", http.StatusServiceUnavailable)
		return
	}

	// Forward request to worker
	client, err := rpc.Dial("tcp", workerAddr)
	if err != nil {
		http.Error(w, "Failed to connect to worker", http.StatusInternalServerError)
		return
	}
	defer client.Close()

	var response WorkResponse
	err = client.Call("WorkerNode.ProcessWork", req, &response)
	if err != nil {
		http.Error(w, "Worker processing failed", http.StatusInternalServerError)
		return
	}

	// Return response to client
	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(response)
}

// ProcessRequest handles incoming requests and routes to workers
func (lb *LoadBalancer) ProcessRequest(w http.ResponseWriter, r *http.Request) {
	// Enable CORS
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Content-Type", "application/json")

	// Handle preflight OPTIONS request
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req WorkRequest

	// This is the only place you should read the body.
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	log.Printf("LoadBalancer decoded request: ID=[%s], Payload=[%s]", req.ID, req.Payload)

	defer r.Body.Close()

	// If you need to debug, print the struct *after* decoding:
	fmt.Printf("Received request struct: %+v\n", req)

	// Get available worker
	var workerAddr string
	if err := lb.GetAvailableWorker(struct{}{}, &workerAddr); err != nil {
		http.Error(w, "No workers available", http.StatusServiceUnavailable)
		return
	}

	// Forward request to worker
	client, err := rpc.Dial("tcp", workerAddr)
	if err != nil {
		http.Error(w, "Failed to connect to worker", http.StatusInternalServerError)
		return
	}
	defer client.Close()

	var response WorkResponse
	// Now 'req' will contain the payload from the JSON body
	err = client.Call("WorkerNode.ProcessWork", req, &response)
	if err != nil {
		http.Error(w, "Worker processing failed", http.StatusInternalServerError)
		return
	}

	// Return response to client
	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(response)
}

// CORS middleware
// func enableCORS(next http.HandlerFunc) http.HandlerFunc {
// 	return func(w http.ResponseWriter, r *http.Request) {
// 		// Set CORS headers
// 		w.Header().Set("Access-Control-Allow-Origin", "https://gzip.badger-services.xyz/")
// 		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
// 		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
// 		w.Header().Set("Access-Control-Allow-Credentials", "true")
// 		w.Header().Set("Access-Control-Max-Age", "86400") // 24 hours
// 		// You may not want to force application/json on all CORS requests
// 		// w.Header().Set("Content-Type", "application/json")

// 		// Handle preflight OPTIONS request
// 		if r.Method == "OPTIONS" {
// 			w.WriteHeader(http.StatusOK)
// 			return
// 		}

// 		// Call the next handler
// 		next(w, r)
// 	}
// }

// enableCORS adds CORS headers dynamically based on allowed origins
func enableCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// List of allowed origins
		allowedOrigins := []string{

			"http://localhost:3000", // for local testing
		}

		origin := r.Header.Get("Origin")

		// Check if the request's Origin is in our allowed list
		allowed := false
		for _, o := range allowedOrigins {
			if o == origin {
				allowed = true
				break
			}
		}

		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}

		// Standard CORS headers
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Max-Age", "86400")

		// Handle preflight request
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next(w, r)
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
	lb := &LoadBalancer{
		workers: make(map[string]*Worker),
	}

	// Register RPC service
	rpc.Register(lb)
	rpc.HandleHTTP()

	// Start RPC server for worker registration
	go func() {
		fmt.Println("Load Balancer RPC server starting on :8060")
		listener, err := net.Listen("tcp", ":8060")
		if err != nil {
			log.Fatal("Listen error:", err)
		}
		http.Serve(listener, nil)
	}()

	// Start HTTP server for client requests
	http.HandleFunc("/process", enableCORS(lb.ProcessRequest))

	http.HandleFunc("/health", enableCORS(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "healthy"})
	}))
	fmt.Println("Load Balancer HTTP server starting on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
