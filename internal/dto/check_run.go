package dto

import "time"

type CheckRun struct {
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
	Conclusion string    `json:"conclusion"`
}
