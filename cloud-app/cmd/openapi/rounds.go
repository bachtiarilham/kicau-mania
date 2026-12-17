package main

import (
	"reflect"

	"kicau.cloud/control/internal/competition/model"
)

func addArenaRoundsSchema(paths, definitions object) {
	for _, schema := range []struct {
		name string
		row  reflect.Type
	}{
		{"PublicRound", reflect.TypeFor[model.PublicRound]()},
		{"RoundWithParticipants", reflect.TypeFor[model.RoundWithParticipants]()},
	} {
		definitions[schema.name] = catalogSchema(schema.row)
		definitions[schema.name+"Page"] = object{"type": "object", "required": []string{"items", "has_more"}, "properties": object{
			"items":       object{"type": "array", "items": object{"$ref": "#/definitions/" + schema.name}},
			"next_cursor": object{"type": "string"},
			"has_more":    object{"type": "boolean"},
		}}
	}
	op := paths["/api/v1/arenas/{arena}/rounds"].(object)["get"].(object)
	op["summary"] = "List arena rounds and confirmed participants"
	op["security"] = []object{{}, {"BearerAuth": []string{}}}
	op["description"] = "Without Authorization, returns public rounds for scheduled or active events in active arenas. A valid bearer token also returns the existing round administration fields. Participants include confirmed registrations only, with bird name, bird code, registration number and perch number when available."
	for _, item := range op["parameters"].([]any) {
		p := item.(object)
		switch p["name"] {
		case "arena", "event_id", "cursor":
			delete(p, "format")
			p["pattern"] = "^[1-9][0-9]*$"
		}
	}
	op["responses"].(object)["200"] = object{"description": "A page of rounds with confirmed participants. With a valid token, data follows RoundWithParticipantsPage.",
		"schema": object{"allOf": []object{
			{"$ref": "#/definitions/Envelope"},
			{"type": "object", "properties": object{"data": object{"$ref": "#/definitions/PublicRoundPage"}}},
		}},
	}
}
