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

func main() {}