#  Distributed Text Classification System


This project is a practical application of this scientific paper [Less is More: Parameter-Free Text Classification with Gzip
](https://arxiv.org/abs/2212.09410) .  



A **multi-tier distributed system** for text classification built with **Go (Load Balancer + Worker)** and **Python (gRPC ML Service)**.  
The system efficiently distributes client requests across worker nodes that communicate with a Python-based gRPC classification service.



---

##  Overview

This system processes HTTP text classification requests from clients through a **Load Balancer**, which routes the job to an available **Worker Node**.  
Each worker uses **gRPC** to communicate with a **Python ML service** (`ClassificationServicer.py`) that performs actual text classification using **Normalized Compression Distance (NCD)** and **k-Nearest Neighbors (kNN)**.

---

##  System Components

### 1 Load Balancer (`loadbalancer.go`)

**Role:**  
Acts as the entry point for clients. Receives HTTP requests, chooses an available worker, and forwards requests via Go RPC.

**Responsibilities:**
- Receives client HTTP requests (`/process` endpoint)
- Forwards work to workers using Go RPC
- Registers and tracks worker availability
- Returns results back to the client

**Ports:**
- HTTP API: `:8080`
- Worker RPC Registration: `:8081`

---

### 2 Worker Node (`worker_grpc.go`)

**Role:**  
Bridges the Go Load Balancer and Python Classification Service using RPC and gRPC.

**Responsibilities:**
- Registers with Load Balancer
- Listens for RPC calls (`ProcessWork`)
- Connects to Python classification service via gRPC
- Forwards text for classification
- Sends result back to Load Balancer

**Ports:**
- Worker RPC Port: e.g. `:9091`
- Connects to Python gRPC Port: `:50051`

---

### 3 Python Classification Service (`ClassificationServicer.py`)

**Role:**  
Performs the actual machine learning task: classifying text based on a CSV dataset using NCD and kNN.

**Responsibilities:**
- Loads training dataset (`data/train.csv`)
- Calculates distances and predicts class
- Exposes gRPC endpoints for classification and health checks

**Ports:**
- gRPC Server: `:50051`

**gRPC Methods:**
- `ClassifyText(ClassificationRequest)`
- `HealthCheck(HealthRequest)`

---

##  Data Flow

| Step | Sender       | Receiver | Protocol | Description |
|------|--------------|-----------|-----------|-------------|
| 1    | Client       | LoadBalancer | HTTP | Sends text for classification |
| 2    | LoadBalancer | WorkerNode | Go RPC | Forwards job to worker |
| 3    | WorkerNode   | ClassificationServicer | gRPC | Requests classification |
| 4    | ClassificationServicer | WorkerNode | gRPC | Returns classification result |
| 5    | WorkerNode | LoadBalancer | RPC | Sends final result |
| 6    | LoadBalancer | Client | HTTP | Returns JSON response |

---


##  Flow



Client → (HTTP) → LoadBalancer → (RPC) → Worker → (gRPC) → Python → (gRPC→RPC→HTTP) → Client


##  Architecture Diagram

 
```
  [ Client ] (HTTP POST /process)
            |
            | HTTP
            ▼
    [ LoadBalancer (Go) ]
    (Port 8080 HTTP / 8081 RPC)
    (Routes to available worker)
            |
    ┌───────┴───────┐
    | RPC           | RPC
    ▼               ▼
[ WorkerNode 1 ]  [ WorkerNode 2 ]
(Go, Port :9091)  (Go, Port :9092)
    |               |
    | gRPC          | gRPC
    ▼               ▼
[ PySvc 1 ]       [ PySvc 2 ]
(Python, :50051)  (Python, :50052)
(Classifies text) (Classifies text)
```


### Setup & Run Instructions

## Step 1: Run the Python Classification Service

```bash
# Navigate to your Python service directory
cd ClassificationServicer

# (Optional) create virtual environment
python -m venv venv
source venv/bin/activate  # on Windows: venv\Scripts\activate

# Install dependencies
pip install -r requirements.txt
# or manually: pip install grpcio grpcio-tools pandas numpy

# Start the Python gRPC service
python ClassificationServicer.py

```

## Step 2: Run the Load Balancer


```bash


cd loadbalancer
go run loadbalancer.go

```
## Step 3: Run a Worker Node

```bash
cd GoWorker
go run worker_grpc.go worker1 9091 localhost:50051

```


## Optional Improvements & Scalability Ideas

###  Performance & Scaling

* Load balancing strategy: Replace naive “first available worker” with round-robin, least busy, or load-weighted scheduling.
* Worker pooling: Auto-scale workers using Kubernetes or Docker swarm.
* Caching layer: Add Redis cache for repeated text classifications.

###  Reliability

* Health checks: Periodically verify that workers and Python service are alive.
* Retry mechanisms: Handle transient worker or gRPC connection failures gracefully.
* Circuit breaker pattern: Prevent cascading failures when Python service is down.

###  Observability

* Prometheus/Grafana metrics: Track latency, throughput, and worker utilization.
* Structured logging: Use zap or logrus in Go for JSON-based logs.
* Tracing: Implement OpenTelemetry spans across HTTP → RPC → gRPC chain.

###  Security

* Use TLS for gRPC communication.
* Add API key authentication or JWT for the HTTP endpoint.
* Restrict LoadBalancer’s RPC and Worker ports to internal networks only.

###  Developer Experience

* Use protobuf-based communication between LoadBalancer and Workers instead of Go RPC for consistency.
* Use Envoy or gRPC Gateway to unify HTTP and gRPC APIs.
* Containerize each component for consistent deployment (Docker + Docker Compose).



## Important Note

The system is currently taking a longer time to analyze the text due to CPU speed limitations of the VPS plan.  
To improve processing speed, you may use the **LZ4 compression algorithm** instead of **Gzip**.  
This change can reduce the processing time by at least half; however, the trade-off will be **increased memory usage**.  

After implementing this change, it is recommended to fine-tune your **dataset** and **K values** to achieve the optimal balance between **accuracy** and **performance**.
