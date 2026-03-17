package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"

	"github.com/google/uuid"
)

// FetchUpstreamToken is the hook function Tyk will call after validating the JWT
func FetchUpstreamToken(rw http.ResponseWriter, r *http.Request) {
	// 1. Generate UUID4 for the CorrelationId
	correlationID := uuid.New().String()

	// 2. Build the specific JSON body your Auth Provider requires
	requestBody, _ := json.Marshal(map[string]string{
		"client_id":     "your-client-id-here",
		"client_secret": "your-client-secret-here",
		"grant_type":    "client_credentials",
		"operational_country":       "your-country-code-here", 
	})

	// ==========================================
	// 🛑 PROOF GENERATOR FOR YOUR CLAIM 🛑
	// ==========================================
	// 1. Print the exact outbound payload to the Tyk Docker Logs
	fmt.Println("\n=== 🚀 OUTBOUND TOKEN REQUEST (TO TOKEN PROVIDER API) INTERCEPTED ===")
	fmt.Println("DESTINATION : POST http://localhost:8080/auth/token")
	fmt.Printf("HEADERS     : Content-Type: application/json, CorrelationId: %s, language: en, key: your-static-key-value, host: your-fixed-host-string\n", correlationID)
	fmt.Printf("PAYLOAD     : %s\n", string(requestBody))
	fmt.Println("=============================================\n")

	// 2. Inject the payload into the final request so httpbin echoes it to your terminal!
	r.Header.Set("X-Proof-Auth-Payload", string(requestBody))
	// ==========================================

	// 3. Construct the outbound HTTP POST request to our dummy Token Provider
	// Note: Because this runs inside Tyk's Docker container, it can call its own localhost
	req, err := http.NewRequest("POST", "http://localhost:8080/auth/token", bytes.NewBuffer(requestBody))
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		return
	}

	// 4. Inject your strictly required upstream headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("CorrelationId", correlationID)
	req.Header.Set("language", "en")
	req.Header.Set("key", "your-static-key-value")
	req.Header.Set("host", "your-fixed-host-string")

	// 5. Fire the request
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		// If upstream auth fails, immediately reject the client's request with a 401
		rw.WriteHeader(http.StatusUnauthorized)
		return
	}
	defer resp.Body.Close()

	// 6. Extract the upstream token from the response payload
	bodyBytes, _ := ioutil.ReadAll(resp.Body)
	var tokenResponse map[string]interface{}
	json.Unmarshal(bodyBytes, &tokenResponse)
	
	upstreamToken := fmt.Sprintf("%v", tokenResponse["access_token"])

	// 7. THE MUTATION: Overwrite the original client request headers!
	// We replace the Client's JWT with the new Upstream Token
	r.Header.Set("Authorization", "Bearer " + upstreamToken)
	
	// Let's also pass the CorrelationId to your backend so you can log it
	r.Header.Set("X-Correlation-Id", correlationID)
}

// Tyk requires an empty main function for plugins
func main() {}