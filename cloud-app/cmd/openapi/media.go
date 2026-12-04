package main

import (
	"reflect"
	"strings"

	"kicau.cloud/control/internal/media/model"
)

func operationAccess(path string) (tag, auth string) {
	switch path {
	case "/api/v1/auth/login", "/api/v1/auth/refresh", "/api/v1/auth/logout":
		return "auth", ""
	case model.LivestreamProgramsPath + "/current":
		return "Livestream Programs", "EngineAuth"
	case model.LivestreamProgramsPath + "/current/ad-playlist", model.LivestreamAdUploadPath:
		return "Livestream Ads", "EngineAuth"
	case model.LivestreamProgramsPath + "/:arena/ads/:id":
		return "Livestream Ads", ""
	case "/api/v1/media/shared-recordings/:id":
		return "Shared Recordings", ""
	}
	resource, _, media := strings.Cut(strings.TrimPrefix(path, "/api/v1/"), "/")
	if resource != "media" || !media {
		return resource, "BearerAuth"
	}
	resource, _, _ = strings.Cut(strings.TrimPrefix(path, "/api/v1/media/"), "/")
	switch resource {
	case "livestream-sessions":
		return "Livestream Sessions", "EngineAuth"
	case "recording-uploads":
		return "Recording Uploads", "EngineAuth"
	case "engine-pairings":
		return "Engine Pairings", "BearerAuth"
	case "recording-ingestions":
		return "Recording Ingestions", "BearerAuth"
	case "recordings":
		return "Recordings", "BearerAuth"
	default:
		panic("missing OpenAPI media tag and security for " + path)
	}
}

func describeMediaPathParam(parameter object, path, method string) {
	switch parameter["name"] {
	case "session":
		parameter["pattern"] = "^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$"
	case "engine_id":
		if method == "POST" {
			parameter["description"] = "Client-generated UUID to pair, or a numeric engine ID to rotate its credential."
		} else {
			parameter["pattern"] = "^[1-9][0-9]*$"
		}
	case "id":
		switch path {
		case "/api/v1/media/shared-recordings/:id":
			parameter["format"] = "uuid"
			parameter["description"] = "Public recording ID from a shared link."
		case model.LivestreamProgramsPath + "/:arena/ads/:id":
			parameter["pattern"] = "^[a-f0-9]{32}$"
		default:
			parameter["pattern"] = "^[1-9][0-9]*$"
		}
	case "arena":
		parameter["pattern"] = "^[1-9][0-9]*$"
	}
}

func addMediaSchemas(paths, definitions object) {
	program := catalogSchema(reflect.TypeFor[model.ProgramRequest]())
	program["required"] = []string{"instance", "mode"}
	programFields := program["properties"].(object)
	programFields["mode"].(object)["enum"] = []string{"OFF", model.ProgramModeAds, model.ProgramModeRound}
	programFields["run_id"].(object)["description"] = "Required in ROUND. Omit in ADS and OFF."
	definitions["LivestreamProgramUpdate"] = program
	definitions["LivestreamPlaylistEdit"] = catalogSchema(reflect.TypeFor[model.PlaylistEdit]())
	definitions["LivestreamPlaylist"] = catalogSchema(reflect.TypeFor[model.Playlist]())
	definitions["LiveGrant"] = catalogSchema(reflect.TypeFor[model.LiveGrant]())
	definitions["SharedRecording"] = catalogSchema(reflect.TypeFor[model.PublicVideoWatch]())

	describe := func(path, method, summary, description, successSchema string, array bool) {
		operation := paths[path].(object)[method].(object)
		operation["summary"] = summary
		operation["description"] = description
		data := object{"$ref": "#/definitions/" + successSchema}
		if array {
			data = object{"type": "array", "items": data}
		}
		success := operation["responses"].(object)["200"].(object)
		success["schema"] = object{"allOf": []object{
			{"$ref": "#/definitions/Envelope"},
			{"type": "object", "properties": object{"data": data}},
		}}
	}
	programPath := model.LivestreamProgramsPath + "/current"
	describe(programPath, "put", "Set the current arena program",
		"The paired device selects OFF, ADS, or ROUND. ROUND returns the RTMPS grant for the composed stream.", "LiveGrant", false)
	describe(programPath+"/ad-playlist", "get", "Get the arena ad playlist",
		"Read the current playlist and revision before editing.", "LivestreamPlaylist", false)
	describe(programPath+"/ad-playlist", "put", "Replace the arena ad playlist",
		"Send the current revision and ordered IDs to retain. Omitted ads are removed. An empty array clears the playlist. A stale revision returns 409.", "LivestreamPlaylist", false)
	describe(model.LivestreamAdUploadPath, "post", "Upload an ad to the arena playlist",
		"Send raw MP4 bytes with Content-Type video/mp4 and the ad name in the query.", "LivestreamPlaylist", false)
	describe("/api/v1/media/livestream-sessions", "post", "Create a livestream publishing session",
		"Request RTMPS publishing grants for the supplied channels.", "LiveGrant", true)
	shared := "/api/v1/media/shared-recordings/{id}"
	describe(shared, "get", "Open a shared recording",
		"Use the public recording ID from the shared link to retrieve playback and download URLs.", "SharedRecording", false)
	for _, status := range []string{"401", "403", "409"} {
		delete(paths[shared].(object)["get"].(object)["responses"].(object), status)
	}
}
