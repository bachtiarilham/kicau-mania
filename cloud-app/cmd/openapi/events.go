package main

import (
	"reflect"

	"kicau.cloud/control/internal/competition/model"
)

const publicEventsPath = "/api/v1/events"

func addPublicEventSchema(paths, definitions object) {
	event := catalogSchema(reflect.TypeFor[model.PublicEvent]())
	fields := event["properties"].(object)
	fields["event_date"].(object)["format"] = "date"
	fields["status"].(object)["enum"] = []string{"SCHEDULED", "ACTIVE"}
	definitions["PublicEvent"] = event
	definitions["PublicEventPage"] = object{
		"type": "object",
		"properties": object{
			"items":       object{"type": "array", "items": object{"$ref": "#/definitions/PublicEvent"}},
			"next_cursor": object{"type": "string"},
			"has_more":    object{"type": "boolean"},
		},
		"required": []string{"items", "has_more"},
	}
	op := paths[publicEventsPath].(object)["get"].(object)
	op["summary"] = "List the public competition schedule"
	op["description"] = "Scheduled and active events at active arenas, ordered by event date and ID. Times use the arena's timezone."
	op["parameters"] = append(op["parameters"].([]any), object{
		"name": "arena_id", "in": "query", "type": "string", "pattern": "^[1-9][0-9]*$",
		"description": "Omit to list events across all active arenas.",
	})
	responses := op["responses"].(object)
	delete(responses, "401")
	delete(responses, "403")
	responses["200"] = object{
		"description": "A page of public events",
		"schema": object{"allOf": []object{
			{"$ref": "#/definitions/Envelope"},
			{"type": "object", "properties": object{"data": object{"$ref": "#/definitions/PublicEventPage"}}},
		}},
	}
}
