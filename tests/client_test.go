package tests

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adyen/adyen-go-api-library/v21/src/adyen"
	"github.com/adyen/adyen-go-api-library/v21/src/common"
	"github.com/adyen/adyen-go-api-library/v21/src/payments"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_UserAgent(t *testing.T) {
	cases := []struct {
		name              string
		appName           string
		expectedUserAgent string
	}{
		{
			name:              "User-Agent without ApplicationName",
			appName:           "",
			expectedUserAgent: fmt.Sprintf("%s/%s", common.LibName, common.LibVersion),
		},
		{
			name:              "User-Agent with ApplicationName",
			appName:           "MyTestApp",
			expectedUserAgent: fmt.Sprintf("%s %s/%s", "MyTestApp", common.LibName, common.LibVersion),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := func(w http.ResponseWriter, r *http.Request) {
				// verify User-Agent header
				userAgent := r.Header.Get("User-Agent")
				require.Equal(t, tc.expectedUserAgent, userAgent)
				// verify adyen-library-name header
				libName := r.Header.Get("adyen-library-name")
				require.Equal(t, common.LibName, libName)
				// verify adyen-library-version header
				libVersion := r.Header.Get("adyen-library-version")
				require.Equal(t, common.LibVersion, libVersion)
				w.WriteHeader(http.StatusOK)
			}
			mockServer := httptest.NewServer(http.HandlerFunc(handler))
			defer mockServer.Close()

			config := &common.Config{
				Environment: common.TestEnv,
				HTTPClient:  mockServer.Client(),
			}

			if tc.appName != "" {
				config.ApplicationName = tc.appName
			}

			client := adyen.NewClient(config)
			client.Payments().PaymentsApi.BasePath = func() string { return mockServer.URL }

			req := client.Payments().PaymentsApi.AuthoriseInput().PaymentRequest(payments.PaymentRequest{})
			_, _, err := client.Payments().PaymentsApi.Authorise(context.Background(), req)
			require.NoError(t, err)
		})
	}
}

func Test_NewAPIError(t *testing.T) {
	tests := []struct {
		name string
		body string
		want common.APIError
	}{
		{
			name: "transfer with interchangeData",
			body: `{"id":"1W1UG35U8A9J5ZLG","status":"captured","events":[{"id":"EV1","status":"captured","type":"accounting","eventsData":[{"type":"interchangeData","interchangeAmount":{"currency":"EUR","value":12}}]}]}`,
		},
		{
			name: "documented error",
			body: `{"status":422,"errorCode":"14_030","message":"Return URL is missing.","errorType":"validation","pspReference":"8816118280275544"}`,
			want: common.APIError{Status: 422, Code: "14_030", Message: "Return URL is missing.", Type: "validation"},
		},
		{
			name: "text status",
			body: `{"status":"422","errorCode":"14_030","message":"Return URL is missing.","errorType":"validation"}`,
			want: common.APIError{Code: "14_030", Message: "Return URL is missing.", Type: "validation"},
		},
		{
			name: "null status",
			body: `{"status":null,"message":"Forbidden","errorType":"security"}`,
			want: common.APIError{Message: "Forbidden", Type: "security"},
		},
		{
			name: "null message",
			body: `{"status":500,"message":null,"errorType":"internal"}`,
			want: common.APIError{Status: 500, Type: "internal"},
		},
		{
			name: "message is an object",
			body: `{"status":500,"message":{"text":"failed"},"errorType":"internal"}`,
			want: common.APIError{Status: 500, Type: "internal"},
		},
		{
			name: "null errorType",
			body: `{"status":500,"message":"failed","errorType":null}`,
			want: common.APIError{Status: 500, Message: "failed"},
		},
		{
			name: "numeric errorType",
			body: `{"status":500,"message":"failed","errorType":7}`,
			want: common.APIError{Status: 500, Message: "failed"},
		},
		{
			name: "no known fields",
			body: `{}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			want.Err = "original error"
			want.RawBody = []byte(tt.body)

			assert.Equal(t, want, common.NewAPIError([]byte(tt.body), "original error"))
		})
	}
}

func Test_UndecodableResponse(t *testing.T) {
	// "amount" does not have the documented type
	body := `{"id":"1W1UG35U8A9J5ZLG","status":"captured","amount":"12.00"}`

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	}))
	defer mockServer.Close()

	client := adyen.NewClient(&common.Config{ApiKey: "YOUR_ADYEN_API_KEY", Environment: common.TestEnv})
	service := client.Transfers()
	service.TransfersApi.BasePath = func() string { return mockServer.URL }

	req := service.TransfersApi.GetTransferInput("1W1UG35U8A9J5ZLG")
	_, httpRes, err := service.TransfersApi.GetTransfer(context.Background(), req)

	require.NotNil(t, httpRes)
	assert.Equal(t, 200, httpRes.StatusCode)
	var apiError common.APIError
	require.ErrorAs(t, err, &apiError)
	assert.Contains(t, apiError.Error(), "cannot unmarshal string into Go struct field")
	assert.Equal(t, body, string(apiError.RawBody))
}
