package core

import "time"

// Clock supplies the current time to services and persistence adapters.
type Clock interface {
	Now() time.Time
}

// SystemClock is the production clock. It returns UTC.
type SystemClock struct{}

// Now returns the current UTC time.
func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}

// ClockFunc adapts a function to the Clock interface. It is useful in tests.
type ClockFunc func() time.Time

// Now returns the function's result in UTC.
func (f ClockFunc) Now() time.Time {
	return f().UTC()
}
