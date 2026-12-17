package model

type PublicRoundParticipant struct {
	RoundID            string  `db:"round_id" json:"-"`
	RegistrationNumber *string `db:"registration_number" json:"registration_number,omitempty"`
	BirdCode           string  `db:"bird_code" json:"bird_code"`
	BirdName           string  `db:"bird_name" json:"bird_name"`
	GantanganNumber    *int    `db:"gantangan_number" json:"gantangan_number,omitempty"`
}

type PublicRound struct {
	ID              string                   `db:"id" json:"id"`
	ArenaID         string                   `db:"arena_id" json:"arena_id"`
	EventID         string                   `db:"event_id" json:"event_id"`
	EventTitle      string                   `db:"event_title" json:"event_title"`
	RoundNumber     int                      `db:"round_number" json:"round_number"`
	Title           string                   `db:"title" json:"title"`
	CategoryName    *string                  `db:"category_name" json:"category_name,omitempty"`
	BirdSpeciesName string                   `db:"bird_species_name" json:"bird_species_name"`
	Status          string                   `db:"status" json:"status"`
	StartTime       *string                  `db:"start_time" json:"start_time,omitempty"`
	EndTime         *string                  `db:"end_time" json:"end_time,omitempty"`
	Participants    []PublicRoundParticipant `json:"participants"`
}

type RoundWithParticipants struct {
	RoundView
	Participants []PublicRoundParticipant `json:"participants"`
}
