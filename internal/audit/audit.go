package audit

import "time"

type Event struct {
	ID         int64     `json:"id"`
	ActorID    *int64    `json:"actor_id,omitempty"`
	RequestID  string    `json:"request_id"`
	ObjectType string    `json:"object_type"`
	ObjectRef  string    `json:"object_ref"`
	Action     string    `json:"action"`
	Outcome    string    `json:"outcome"`
	Details    string    `json:"details"`
	OccurredAt time.Time `json:"occurred_at"`
}

func Success(actorID int64, requestID, objectType, objectRef, action, details string, at time.Time) Event {
	return Event{
		ActorID:    &actorID,
		RequestID:  requestID,
		ObjectType: objectType,
		ObjectRef:  objectRef,
		Action:     action,
		Outcome:    "success",
		Details:    details,
		OccurredAt: at.UTC(),
	}
}

func Failure(actorID *int64, requestID, objectType, objectRef, action, details string, at time.Time) Event {
	return Event{
		ActorID:    actorID,
		RequestID:  requestID,
		ObjectType: objectType,
		ObjectRef:  objectRef,
		Action:     action,
		Outcome:    "failure",
		Details:    details,
		OccurredAt: at.UTC(),
	}
}
