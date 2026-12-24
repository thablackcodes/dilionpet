package models

import (
	"strings"
	"time"
)

// PuppyStatus controls whether a puppy profile is for sale, sold out or
// hidden from the public puppies page.
type PuppyStatus string

const (
	PuppyAvailable PuppyStatus = "AVAILABLE"
	PuppySold      PuppyStatus = "SOLD"
	PuppyHidden    PuppyStatus = "HIDDEN"
)

// PuppyImage is one photo on a puppy profile. ImageURL is the browser-facing
// URL of the photo (a /media/puppies/ address for uploads).
type PuppyImage struct {
	ID       string
	PuppyID  string
	Position int
	ImageURL string
}

// Puppy is one puppy (or litter) profile shown on the puppies-for-sale page.
type Puppy struct {
	ID             string
	Name           string
	Breed          string
	Gender         string // "Male", "Female" or "" when not stated
	AgeLabel       string // free text, e.g. "8 weeks"
	Price          float64
	AvailableCount int
	Description    string // litter description, shown beside the parents
	SireDetails    string // father details, when available
	DamDetails     string // mother details, when available
	Status         PuppyStatus
	Featured       bool
	ImageURL       string // primary photo
	Images         []PuppyImage
	CreatedAt      time.Time
}

// DisplayName falls back to the breed when the puppy has no name.
func (p Puppy) DisplayName() string {
	if n := strings.TrimSpace(p.Name); n != "" {
		return n
	}
	return p.Breed
}

// IsForSale reports whether the puppy can currently be bought.
func (p Puppy) IsForSale() bool {
	return p.Status == PuppyAvailable && p.AvailableCount > 0
}

// HasParents reports whether any parent details were recorded.
func (p Puppy) HasParents() bool {
	return strings.TrimSpace(p.SireDetails) != "" || strings.TrimSpace(p.DamDetails) != ""
}
