package api

import (
	"bussola/internal/explorer"
	"net/http"
)

// Status is the HTTP boundary for explorer failures.
func Status(err error) int {
	switch err {
	case nil:
		return http.StatusOK
	case explorer.InvalidRequest:
		return http.StatusBadRequest
	case explorer.NotFound:
		return http.StatusNotFound
	case explorer.RateLimited:
		return http.StatusTooManyRequests
	case explorer.Unavailable:
		return http.StatusServiceUnavailable
	case explorer.TimedOut:
		return http.StatusGatewayTimeout
	default:
		return http.StatusBadGateway
	}
}
