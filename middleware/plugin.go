package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Global variables to hold our cached token and expiration in gateway memory
var (
	cachedToken string
	tokenExpiry time.Time
	cacheMutex  sync.RWMutex
)

// FetchUpstreamToken is the hook function Tyk will call
func FetchUpstreamToken(rw http.ResponseWriter, r *http.Request) {
	// ==========================================
	// 1. CACHE READ: Check if we already have a valid token
	// ==========================================
	cacheMutex.RLock() // Lock for safe reading across concurrent requests
	if cachedToken != "" && time.Now().Before(tokenExpiry) {
		validToken := cachedToken
		cacheMutex.RUnlock()

		fmt.Println("\n=== ⚡ CACHE HIT: SKIPPING HTTP CALL ===")
		
		// Generate a fresh CorrelationID for this specific client request
		correlationID := uuid.New().String()
		
		r.Header.Set("Authorization", "Bearer "+validToken)
		r.Header.Set("X-Correlation-Id", correlationID)
		return
	}
	cacheMutex.RUnlock()

	// ==========================================
	// 2. CACHE MISS: We must fetch a new token
	// ==========================================
	fmt.Println("\n=== 🐢 CACHE MISS: FETCHING NEW TOKEN ===")
	correlationID := uuid.New().String()

	requestBody, _ := json.Marshal(map[string]string{
		"client_id":     "your-client-id-here",
		"client_secret": "your-client-secret-here",
		"grant_type":    "client_credentials",
		"country":       "your-country-code-here",
	})

	req, err := http.NewRequest("POST", "http://localhost:8080/auth/token", bytes.NewBuffer(requestBody))
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("CorrelationId", correlationID)
	req.Header.Set("language", "en")
	req.Header.Set("key", "your-static-key-value")
	req.Header.Set("host", "your-fixed-host-string")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		rw.WriteHeader(http.StatusUnauthorized)
		return
	}
	defer resp.Body.Close()

	bodyBytes, _ := ioutil.ReadAll(resp.Body)
	var tokenResponse map[string]interface{}
	json.Unmarshal(bodyBytes, &tokenResponse)

	upstreamToken := fmt.Sprintf("%v", tokenResponse["access_token"])

	// Safely parse the 'expires_in' number from the JSON (Go parses JSON numbers as float64)
	expiresInFloat, ok := tokenResponse["expires_in"].(float64)
	var expiresInSeconds int
	if ok {
		expiresInSeconds = int(expiresInFloat)
	} else {
		expiresInSeconds = 3600 // Fallback if missing
	}

	// ==========================================
	// 3. CACHE WRITE: Save the new token to memory
	// ==========================================
	cacheMutex.Lock() // Lock for writing
	cachedToken = upstreamToken
	// Subtract a 5-second buffer so we don't accidentally serve a token expiring in the next millisecond
	tokenExpiry = time.Now().Add(time.Duration(expiresInSeconds-5) * time.Second)
	cacheMutex.Unlock()

	// ==========================================
	// 4. MUTATE ORIGINAL REQUEST
	// ==========================================
	r.Header.Set("Authorization", "Bearer "+upstreamToken)
	r.Header.Set("X-Correlation-Id", correlationID)
}

// DynamicRouter intercepts the request, inspects headers/body, and alters the destination
func DynamicRouter(rw http.ResponseWriter, r *http.Request) {
	
	// 1. Extract our specific routing header
	routeKey := r.Header.Get("X-Route-Key")

	// 2. Safely read the JSON body
	bodyBytes, err := ioutil.ReadAll(r.Body)
	if err != nil {
		rw.WriteHeader(http.StatusBadRequest)
		return
	}

	// CRITICAL: Restore the body stream so our downstream backend still receives the payload!
	r.Body = ioutil.NopCloser(bytes.NewBuffer(bodyBytes))

	// Parse the JSON payload
	var payload map[string]interface{}
	json.Unmarshal(bodyBytes, &payload)

	// Extract a specific value from the body (e.g., checking a "tenant_type" field)
	tenantType, _ := payload["tenant_type"].(string)

	// 3. Execute your Dynamic Routing Logic
	if routeKey == "premium-client" && tenantType == "enterprise" {
		fmt.Println("\n=== 🔀 REROUTING TO ENTERPRISE MICROSERVICE ===")
		
		// We use /anything/ so httpbin accepts the fake route and echoes it back!
		r.URL.Path = "/anything/enterprise-backend-processor"
		
	} else if routeKey == "beta-client" {
		fmt.Println("\n=== 🔀 REROUTING TO BETA MICROSERVICE ===")
		
		r.URL.Path = "/anything/beta-backend-processor"
		
	} else {
		fmt.Println("\n=== ➡️ PROCEEDING TO DEFAULT UPSTREAM ===")
	}
}

func main() {}