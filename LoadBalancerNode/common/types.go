package common

// Shared data types for RPC / JSON between load balancer and workers.

type WorkRequest struct {
	ID      string `json:"ID"`
	Payload string `json:"Payload"`
}

type ClassificationDetails struct {
	OriginalText     string `json:"original_text"`
	ClassifiedTopic  string `json:"classified_topic"`
	ClassIndex       int32  `json:"class_index"`
	ProcessingTime   string `json:"processing_time"`
	NeighborsChecked int32  `json:"neighbors_checked"`
}

type WorkResponse struct {
	ID       string                `json:"ID"`
	Result   string                `json:"Result"`
	WorkerID string                `json:"WorkerID"`
	Details  ClassificationDetails `json:"Details,omitempty"`
}

type WorkerRegistration struct {
	WorkerID string
	Address  string
}

type WorkerStatus struct {
	WorkerID string
	Busy     bool
}
