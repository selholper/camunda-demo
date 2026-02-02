package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

const (
	// Camunda REST API settings
	camundaRestURL = "http://localhost:8080/engine-rest"
	workerID       = "go-worker"
	lockDuration   = 60000 // 60 seconds in milliseconds
)

// RequestData represents the data structure for our process
type RequestData struct {
	RequestID   string `json:"requestId"`
	Description string `json:"description"`
	Amount      int    `json:"amount"`
	Status      string `json:"status"`
}

// ExternalTask represents an external task from Camunda
type ExternalTask struct {
	ID                  string                 `json:"id"`
	ProcessInstanceID   string                 `json:"processInstanceId"`
	TopicName           string                 `json:"topicName"`
	WorkerID            string                 `json:"workerId"`
	Variables           map[string]interface{} `json:"variables"`
	BusinessKey         string                 `json:"businessKey"`
	Retries             int                    `json:"retries"`
	LockExpirationTime  string                 `json:"lockExpirationTime"`
}

// FetchAndLockRequest represents the request to fetch external tasks
type FetchAndLockRequest struct {
	WorkerID   string `json:"workerId"`
	MaxTasks   int    `json:"maxTasks"`
	UsePriority bool  `json:"usePriority"`
	Topics     []Topic `json:"topics"`
}

// Topic represents a topic to fetch tasks from
type Topic struct {
	TopicName    string `json:"topicName"`
	LockDuration int    `json:"lockDuration"`
}

// CompleteTaskRequest represents the request to complete an external task
type CompleteTaskRequest struct {
	WorkerID string                 `json:"workerId"`
	Variables map[string]interface{} `json:"variables"`
}

func main() {
	// Get Camunda REST URL from environment or use default
	restURL := os.Getenv("CAMUNDA_REST_URL")
	if restURL == "" {
		restURL = camundaRestURL
	}

	log.Printf("Connecting to Camunda at: %s", restURL)

	ctx := context.Background()

	// Wait for Camunda to be ready
	waitForCamunda(restURL)

	// Deploy BPMN process
	deployProcess(ctx, restURL)

	// Start a process instance
	startProcessInstance(ctx, restURL)

	// Start workers to handle external tasks
	startWorkers(ctx, restURL)

	// Keep the application running
	log.Println("Workers started. Press Ctrl+C to stop...")
	select {}
}

// waitForCamunda waits for Camunda to be ready
func waitForCamunda(restURL string) {
	maxRetries := 30
	for i := 0; i < maxRetries; i++ {
		resp, err := http.Get(fmt.Sprintf("%s/engine", restURL))
		if err == nil && resp.StatusCode == 200 {
			log.Println("Camunda is ready!")
			resp.Body.Close()
			return
		}
		if resp != nil {
			resp.Body.Close()
		}
		log.Printf("Waiting for Camunda... (attempt %d/%d)", i+1, maxRetries)
		time.Sleep(2 * time.Second)
	}
	log.Fatal("Camunda is not ready after maximum retries")
}

// deployProcess deploys the BPMN process to Camunda
func deployProcess(ctx context.Context, restURL string) {
	// Read BPMN file
	bpmnFile, err := os.Open("process.bpmn")
	if err != nil {
		log.Fatalf("Failed to open BPMN file: %v", err)
	}
	defer bpmnFile.Close()

	// Create multipart form data
	var requestBody bytes.Buffer
	writer := &requestBody
	boundary := "----WebKitFormBoundary7MA4YWxkTrZu0gW"
	
	fmt.Fprintf(writer, "--%s\r\n", boundary)
	fmt.Fprintf(writer, "Content-Disposition: form-data; name=\"deployment-name\"\r\n\r\n")
	fmt.Fprintf(writer, "approval-process-deployment\r\n")
	fmt.Fprintf(writer, "--%s\r\n", boundary)
	fmt.Fprintf(writer, "Content-Disposition: form-data; name=\"deployment-source\"\r\n\r\n")
	fmt.Fprintf(writer, "go-worker\r\n")
	fmt.Fprintf(writer, "--%s\r\n", boundary)
	fmt.Fprintf(writer, "Content-Disposition: form-data; name=\"process.bpmn\"; filename=\"process.bpmn\"\r\n")
	fmt.Fprintf(writer, "Content-Type: application/xml\r\n\r\n")
	
	io.Copy(writer, bpmnFile)
	fmt.Fprintf(writer, "\r\n--%s--\r\n", boundary)

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", 
		fmt.Sprintf("%s/deployment/create", restURL), &requestBody)
	if err != nil {
		log.Fatalf("Failed to create request: %v", err)
	}
	req.Header.Set("Content-Type", fmt.Sprintf("multipart/form-data; boundary=%s", boundary))

	// Send request
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Failed to deploy process: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		log.Fatalf("Failed to deploy process. Status: %d, Body: %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err == nil {
		log.Printf("Process deployed successfully. Deployment ID: %v", result["id"])
	} else {
		log.Println("Process deployed successfully")
	}
}

// startProcessInstance starts a new instance of the approval process
func startProcessInstance(ctx context.Context, restURL string) {
	variables := map[string]interface{}{
		"requestId": map[string]interface{}{
			"value": fmt.Sprintf("REQ-%d", time.Now().Unix()),
			"type":  "String",
		},
		"description": map[string]interface{}{
			"value": "Заявка на покупку оборудования",
			"type":  "String",
		},
		"amount": map[string]interface{}{
			"value": 50000,
			"type":  "Integer",
		},
		"status": map[string]interface{}{
			"value": "pending",
			"type":  "String",
		},
	}

	requestBody := map[string]interface{}{
		"variables": variables,
	}

	jsonData, _ := json.Marshal(requestBody)
	req, err := http.NewRequestWithContext(ctx, "POST",
		fmt.Sprintf("%s/process-definition/key/approval-process/start", restURL),
		bytes.NewBuffer(jsonData))
	if err != nil {
		log.Fatalf("Failed to create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Failed to start process instance: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		log.Fatalf("Failed to start process instance. Status: %d, Body: %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err == nil {
		log.Printf("Process instance created with ID: %v", result["id"])
	}
}

// startWorkers starts workers to handle external tasks
func startWorkers(ctx context.Context, restURL string) {
	// Worker for "check-request" task
	go pollExternalTasks(ctx, restURL, "check-request", handleCheckRequest)

	// Worker for "approve-request" task
	go pollExternalTasks(ctx, restURL, "approve-request", handleApproveRequest)
}

// pollExternalTasks polls for external tasks
func pollExternalTasks(ctx context.Context, restURL string, topicName string, handler func(string, ExternalTask, string)) {
	log.Printf("Worker started for topic: %s", topicName)
	
	for {
		select {
		case <-ctx.Done():
			return
		default:
			tasks := fetchAndLock(restURL, topicName)
			for _, task := range tasks {
				handler(restURL, task, topicName)
			}
			time.Sleep(1 * time.Second)
		}
	}
}

// fetchAndLock fetches and locks external tasks
func fetchAndLock(restURL string, topicName string) []ExternalTask {
	requestBody := FetchAndLockRequest{
		WorkerID:   workerID,
		MaxTasks:   1,
		UsePriority: true,
		Topics: []Topic{
			{
				TopicName:    topicName,
				LockDuration: lockDuration,
			},
		},
	}

	jsonData, _ := json.Marshal(requestBody)
	resp, err := http.Post(
		fmt.Sprintf("%s/external-task/fetchAndLock", restURL),
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		log.Printf("Error fetching tasks: %v", err)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil
	}

	var tasks []ExternalTask
	if err := json.NewDecoder(resp.Body).Decode(&tasks); err != nil {
		log.Printf("Error decoding tasks: %v", err)
		return nil
	}

	return tasks
}

// handleCheckRequest handles the "check-request" task
func handleCheckRequest(restURL string, task ExternalTask, topicName string) {
	log.Printf("Processing %s task (Task ID: %s)", topicName, task.ID)

	// Parse variables
	variables := task.Variables
	requestID := ""
	amount := 0

	if reqID, ok := variables["requestId"].(map[string]interface{}); ok {
		requestID = reqID["value"].(string)
	} else if reqID, ok := variables["requestId"].(string); ok {
		requestID = reqID
	}

	if amt, ok := variables["amount"].(map[string]interface{}); ok {
		amount = int(amt["value"].(float64))
	} else if amt, ok := variables["amount"].(float64); ok {
		amount = int(amt)
	}

	log.Printf("Checking request %s with amount %d", requestID, amount)

	// Simulate checking logic
	approved := amount < 100000 // Approve if amount is less than 100000

	// Prepare variables for completion
	resultVariables := make(map[string]interface{})
	if approved {
		resultVariables["status"] = map[string]interface{}{
			"value": "checked",
			"type":  "String",
		}
		resultVariables["checkResult"] = map[string]interface{}{
			"value": "approved",
			"type":  "String",
		}
		log.Printf("Request %s checked and approved", requestID)
	} else {
		resultVariables["status"] = map[string]interface{}{
			"value": "checked",
			"type":  "String",
		}
		resultVariables["checkResult"] = map[string]interface{}{
			"value": "rejected",
			"type":  "String",
		}
		log.Printf("Request %s checked and rejected (amount too high)", requestID)
	}

	completeTask(restURL, task.ID, resultVariables)
	log.Printf("Task %s completed successfully", task.ID)
}

// handleApproveRequest handles the "approve-request" task
func handleApproveRequest(restURL string, task ExternalTask, topicName string) {
	log.Printf("Processing %s task (Task ID: %s)", topicName, task.ID)

	// Parse variables
	variables := task.Variables
	requestID := ""
	checkResult := ""

	if reqID, ok := variables["requestId"].(map[string]interface{}); ok {
		requestID = reqID["value"].(string)
	} else if reqID, ok := variables["requestId"].(string); ok {
		requestID = reqID
	}

	if result, ok := variables["checkResult"].(map[string]interface{}); ok {
		checkResult = result["value"].(string)
	} else if result, ok := variables["checkResult"].(string); ok {
		checkResult = result
	}

	log.Printf("Approving request %s (check result: %s)", requestID, checkResult)

	// Prepare variables for completion
	resultVariables := map[string]interface{}{
		"status": map[string]interface{}{
			"value": "approved",
			"type":  "String",
		},
		"finalStatus": map[string]interface{}{
			"value": "completed",
			"type":  "String",
		},
	}

	completeTask(restURL, task.ID, resultVariables)
	log.Printf("Request %s approved and process completed", requestID)
}

// completeTask completes an external task
func completeTask(restURL string, taskID string, variables map[string]interface{}) {
	requestBody := CompleteTaskRequest{
		WorkerID: workerID,
		Variables: variables,
	}

	jsonData, _ := json.Marshal(requestBody)
	req, err := http.NewRequest("POST",
		fmt.Sprintf("%s/external-task/%s/complete", restURL, taskID),
		bytes.NewBuffer(jsonData))
	if err != nil {
		log.Printf("Failed to create complete request: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("Failed to complete task %s: %v", taskID, err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != 204 {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("Failed to complete task %s. Status: %d, Body: %s", taskID, resp.StatusCode, string(body))
	}
}
