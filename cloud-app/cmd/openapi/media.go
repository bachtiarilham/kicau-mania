package main

import (
	"reflect"
	"strings"

	"kicau.cloud/control/internal/media/model"
)

const programFocusRoute = model.LivestreamProgramsPath + "/:arena/focus/:run/:slot"

func operationAccess(path string) (tag, auth string) {
	switch path {
	case publicEventsPath:
		return "Event Schedule", ""
	case model.LivestreamProgramsPath + "/current" + model.AudioMetricsSuffix:
		return "Livestream Audio Metrics", "EngineAuth"
	case model.LivestreamProgramsPath + "/:arena" + model.AudioMetricsSuffix:
		return "Livestream Audio Metrics", ""
	case "/api/v1/auth/login", "/api/v1/auth/refresh", "/api/v1/auth/logout":
		return "auth", ""
	case model.LivestreamProgramsPath + "/current", model.LivestreamProgramsPath + "/current/focus-events", model.LivestreamProgramsPath + "/current/primary":
		return "Livestream Programs", "EngineAuth"
	case programFocusRoute:
		return "Livestream Programs", ""
	case model.LivestreamProgramsPath + "/current/ad-playlist", model.LivestreamAdUploadPath:
		return "Livestream Ads", "EngineAuth"
	case model.LivestreamProgramsPath + "/:arena/ads/:id":
		return "Livestream Ads", ""
	case "/api/v1/media/shared-recordings/:id":
		return "Shared Recordings", "BearerAuth"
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
	case "engine-pairing":
		return "Engine Pairings", "EngineAuth"
	case "engine-pairings":
		return "Engine Pairings", "BearerAuth"
	case "recording-ingestions":
		return "Recording Ingestions", "BearerAuth"
	case "recordings", "my-recordings":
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
			parameter["description"] = "Recording UUID from the shared link."
		case model.LivestreamProgramsPath + "/:arena/ads/:id":
			parameter["pattern"] = "^[a-f0-9]{32}$"
		default:
			parameter["pattern"] = "^[1-9][0-9]*$"
		}
	case "arena":
		parameter["pattern"] = "^[1-9][0-9]*$"
	case "run":
		parameter["pattern"] = "^[a-f0-9]{32}$"
	case "slot":
		parameter["type"] = "integer"
		parameter["minimum"] = 0
		parameter["maximum"] = 23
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
	definitions["LivestreamProgramGrant"] = catalogSchema(reflect.TypeFor[model.ProgramGrant]())
	definitions["LivestreamPrimaryCommand"] = catalogSchema(reflect.TypeFor[model.PrimaryCommand]())
	definitions["LivestreamPrimaryPlayback"] = catalogSchema(reflect.TypeFor[model.PrimaryPlayback]())
	definitions["SharedRecording"] = catalogSchema(reflect.TypeFor[model.ParticipantRecordingWatch]())
	definitions["ParticipantRecording"] = catalogSchema(reflect.TypeFor[model.ParticipantRecording]())
	definitions["ParticipantRecordingPage"] = object{"type": "object", "properties": object{
		"items":       object{"type": "array", "items": object{"$ref": "#/definitions/ParticipantRecording"}},
		"next_cursor": object{"type": "string"}, "has_more": object{"type": "boolean"},
	}, "required": []string{"items", "has_more"}}
	definitions["SignedRecording"] = catalogSchema(reflect.TypeFor[model.SignedRecording]())
	addAudioMetricSchemas(paths, definitions)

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
		"The paired device selects OFF, ADS, or ROUND. ROUND returns the RTMPS publishing URL for the grid and the requested focus publishing URLs keyed by tile index.", "LivestreamProgramGrant", false)
	focus := paths[model.LivestreamProgramsPath+"/{arena}/focus/{run}/{slot}"].(object)["put"].(object)
	focus["summary"] = "Request a higher-quality livestream for one camera"
	focus["operationId"] = "putLivestreamProgramFocus"
	focus["parameters"] = append(focus["parameters"].([]any), object{"name": "activate", "in": "query", "type": "string", "enum": []string{"1"}})
	focus["description"] = "Send PUT with activate=1 on selection. Renew every 5 seconds without activate. Location may return 404 until publishing starts. The catalog also provides stream_url."
	events := paths[programPath+"/focus-events"].(object)["get"].(object)
	events["summary"] = "Wait up to eight seconds for a focus activation in the paired arena"
	events["operationId"] = "waitForProgramFocus"
	events["parameters"] = []object{{"in": "query", "name": "run_id", "type": "string", "required": true, "pattern": "^[a-f0-9]{32}$"}}
	events["description"] = "When data.changed is true, refresh the program grant. Continue periodic heartbeats independently."
	responses := focus["responses"].(object)
	for _, status := range []string{"200", "401", "403", "409"} {
		delete(responses, status)
	}
	responses["204"] = object{"description": "Focus request accepted for 15 seconds", "headers": object{"Location": object{"type": "string", "description": "Relative HLS playlist path"}}}
	responses["429"].(object)["description"] = "Request rate limit exceeded"
	describe(programPath+"/primary", "put", "Control the primary livestream screen",
		"Select OVERVIEW, one VIDEO, or a looping PLAYLIST in the active program instance. Use command_id for retries and expected_id for the current playback identity.", "LivestreamPrimaryPlayback", false)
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
		"Requires the participant scope and ownership of the registration. Unavailable and expired recordings return 404.", "SharedRecording", false)
	describe("/api/v1/media/my-recordings", "get", "List the participant's active recordings",
		"Requires the participant scope. Lists recordings newest first across all arenas for the authenticated registration owner.", "ParticipantRecordingPage", false)
	describe("/api/v1/media/recordings/{id}/download", "get", "Download an active recording",
		"The signed URL is valid for up to 60 seconds and cannot outlive the recording. Expired recordings return 404.", "SignedRecording", false)
}

func addAudioMetricSchemas(paths, definitions object) {
	const run = "b76f15f42ad443338c2c354ddb499335e"
	camera := model.AudioMetricCamera{ChannelID: "lapak01", Name: "Lapak 01"}
	point := model.AudioMetricPoint{AtMS: 1796385600200, PeakDBFS: -20.1, RMSDBFS: -28.5}
	batch := catalogSchema(reflect.TypeFor[model.AudioMetricBatch]())
	batch["example"] = model.AudioMetricBatch{
		RunID: run, Cameras: []model.AudioMetricCamera{camera},
		Samples: []model.AudioMetricSample{{ChannelID: camera.ChannelID, AudioMetricPoint: point}},
	}
	definitions["LivestreamAudioMetricBatch"] = batch
	history := catalogSchema(reflect.TypeFor[model.AudioMetricHistory]())
	definitions["LivestreamAudioMetricHistory"] = history
	get := paths[model.LivestreamProgramsPath+"/{arena}"+model.AudioMetricsSuffix].(object)["get"].(object)
	get["summary"] = "Get per-camera audio history for live playback"
	get["operationId"] = "getLivestreamAudioMetrics"
	get["description"] = "Use audio_metrics_url from the program catalog and append the inclusive bounds in Unix milliseconds from the HLS playback timeline. The maximum range is 12 seconds. Empty sample arrays mean the camera has no measurements in range."
	get["parameters"] = append(get["parameters"].([]any),
		object{"name": "run_id", "in": "query", "type": "string", "required": true, "pattern": "^[a-f0-9]{32}$", "description": "Use the run from audio_metrics_url."},
		object{"name": "from_ms", "in": "query", "type": "integer", "format": "int64", "required": true, "minimum": 1},
		object{"name": "to_ms", "in": "query", "type": "integer", "format": "int64", "required": true, "minimum": 1})
	get["responses"].(object)["200"] = object{
		"description": "Camera roster and timestamped audio levels",
		"schema": object{"allOf": []object{
			{"$ref": "#/definitions/Envelope"},
			{"type": "object", "properties": object{"data": object{"$ref": "#/definitions/LivestreamAudioMetricHistory"}}},
		}},
		"examples": object{"application/json": object{"success": true, "message": "Berhasil",
			"data": model.AudioMetricHistory{RunID: run, Cameras: []model.AudioMetricSeries{
				{AudioMetricCamera: camera, Samples: []model.AudioMetricPoint{point}},
			}},
		}},
	}
	post := paths[model.LivestreamProgramsPath+"/current"+model.AudioMetricsSuffix].(object)["post"].(object)
	post["summary"] = "Publish per-camera audio measurements"
	post["operationId"] = "postLivestreamAudioMetrics"
	post["description"] = "The paired owner of the current ROUND sends one batch per second. Use Unix milliseconds and keep the camera order from the live video grid. Each sample contains timestamped peak and RMS levels."
}
