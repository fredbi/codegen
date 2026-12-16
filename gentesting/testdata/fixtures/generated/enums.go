package generated

import "time"

// Status is a string enum.
type Status string

// Values of Status.
const (
	StatusAvailable Status = "available"
	StatusSold      Status = "sold"
)

// String returns the status as a string.
func (s Status) String() string { return string(s) }

// Day is a date, declared as strfmt.Date is.
type Day time.Time

// Equal reports whether d and o are the same instant.
func (d Day) Equal(o Day) bool { return time.Time(d).Equal(time.Time(o)) }

// Days of the calendar.
var (
	DayOne = Day(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	DayTwo = Day(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
)

// Anything is a variable of an interface type.
var Anything any = "anything"

// Values of the status and statusCode properties of a pet, typed string as go-swagger writes property enums.
const (
	PetStatusAvailable string = "available"
	PetStatusSold      string = "sold"
	PetStatusCodeOk    string = "ok"
)
