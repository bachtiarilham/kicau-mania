package main

import (
	"reflect"
	"strings"
	"time"

	"kicau.cloud/control/internal/livestream"
	"kicau.cloud/control/internal/media/model"
)

func addPublicLivestream(paths, definitions object) {
	program := catalogSchema(reflect.TypeFor[livestream.PublicCatalog[livestream.Program]]())
	fields := program["properties"].(object)["data"].(object)["items"].(object)["properties"].(object)
	fields["mode"].(object)["enum"] = []string{model.ProgramModeAds, model.ProgramModeRound}
	fields["revision"].(object)["description"] = "Ad playlist revision. Reload the playlist when this value changes."
	fields["ads"].(object)["description"] = "Ordered ad playlist. Resolve each ad URL against the gateway origin."
	fields["stream_url"].(object)["description"] = "Gateway-relative HLS playlist URL. Present only in ROUND when the stream is ready."
	fields["primary"].(object)["description"] = "Primary playback and the overview HLS URL when ready. Video start and duration are expressed in milliseconds."
	fields["server_time_ms"].(object)["description"] = "Catalog server time in Unix milliseconds for synchronizing playback."
	fields["audio_metrics_url"].(object)["description"] = "Gateway-relative history endpoint including run_id. Present when the ROUND stream and the camera roster are ready. Append from_ms and to_ms in Unix milliseconds."
	tileFields := fields["tiles"].(object)["items"].(object)["properties"].(object)
	tileFields["focus_url"].(object)["description"] = "Gateway-relative endpoint to request this camera's higher-quality stream."
	tileFields["stream_url"].(object)["description"] = "Gateway-relative HLS playlist for the camera. Present when its focus stream is ready."
	definitions["LivestreamProgramCatalog"] = program
	definitions["LivestreamCameraCatalog"] = catalogSchema(reflect.TypeFor[livestream.PublicCatalog[livestream.Stream]]())

	paths[livestream.PublicProgramsPath] = publicLivestreamGet("Livestream Programs", "getLivestreamPrograms", "Get arena livestream programs",
		"Mobile and web viewer flow:\n\n"+
			"1. Fetch this catalog when the viewer opens. The web viewer polls it about every 5 seconds. An empty data array means there are no active programs.\n"+
			"2. Select an arena by arena_id. Use primary when present. Resolve the active video by its ID in ads and follow the redirect, or play overview_url. Legacy ADS programs without primary use the ordered ad list. See [Open a public livestream ad](#/Livestream%20Ads/getLivestreamAd).\n"+
			"3. In ROUND, play the program's stream_url when it appears. See [Play the HLS stream](#/Livestream%20Programs/getLivestreamPlaylist).\n"+
			"4. When a viewer focuses on a camera, request its focus_url and switch to its stream_url when ready. See [Request a higher-quality livestream](#/Livestream%20Programs/putLivestreamProgramFocus). Resolve media and focus URLs against the same HTTPS origin as this catalog.",
		[]string{"application/json", "text/plain"}, nil, catalogResponses("LivestreamProgramCatalog"))
	paths[livestream.PublicStreamsPath] = publicLivestreamGet("Livestream Cameras", "getLivestreamCameras", "Get the camera catalog",
		"Camera-level catalog for existing viewers. Use "+livestream.PublicProgramsPath+" for the arena program shown by the web and mobile viewer.",
		[]string{"application/json", "text/plain"}, nil, catalogResponses("LivestreamCameraCatalog"))
	paths[model.LivestreamProgramsPath+"/{arena}/ads/{id}"] = publicLivestreamGet("Livestream Ads", "getLivestreamAd", "Open a public livestream ad",
		"Use the ad URL returned by the program catalog. Follow the redirect to the MP4. Fetch the original URL again when playback needs a fresh redirect.",
		[]string{"text/html", "application/json"}, []object{
			{"name": "arena", "in": "path", "type": "string", "required": true, "pattern": "^[1-9][0-9]*$"},
			{"name": "id", "in": "path", "type": "string", "required": true, "pattern": "^[a-f0-9]{32}$"},
		}, object{
			"307": object{"description": "Temporary redirect to the MP4", "headers": object{"Location": object{"type": "string"}}},
			"404": object{"description": "Ad is unavailable", "schema": object{"$ref": "#/definitions/Envelope"}},
			"503": object{"description": "Ad storage is unavailable", "schema": object{"$ref": "#/definitions/Envelope"}},
		})
	paths[livestream.PublicHLSPrefix+"{stream}"+livestream.HLSPlaylistSuffix] = publicLivestreamGet("Livestream Programs", "getLivestreamPlaylist", "Play the HLS stream",
		"Open the exact stream_url from the program catalog. Let the HLS player follow the URLs for any additional playlists and segments.",
		[]string{"application/vnd.apple.mpegurl"}, []object{
			{"name": "stream", "in": "path", "type": "string", "required": true, "description": "Stream path component supplied in stream_url"},
		}, object{
			"200": object{"description": "HLS playlist", "schema": object{"type": "string"}},
			"404": object{"description": "Stream is unavailable"},
		})
}

func publicLivestreamGet(tag, operationID, summary, description string, produces []string, parameters []object, responses object) object {
	get := object{
		"summary": summary, "operationId": operationID, "description": description, "tags": []string{tag},
		"security": []object{}, "produces": produces, "responses": responses,
	}
	if len(parameters) > 0 {
		get["parameters"] = parameters
	}
	return object{"get": get}
}

func catalogResponses(definition string) object {
	return object{
		"200": object{"description": "Current catalog", "schema": object{"$ref": "#/definitions/" + definition}},
		"503": object{"description": "Catalog unavailable", "schema": object{"type": "string"}},
	}
}

func catalogSchema(value reflect.Type) object {
	if value == reflect.TypeFor[time.Time]() {
		return object{"type": "string", "format": "date-time"}
	}
	switch value.Kind() {
	case reflect.Pointer:
		return catalogSchema(value.Elem())
	case reflect.String:
		return object{"type": "string"}
	case reflect.Bool:
		return object{"type": "boolean"}
	case reflect.Int:
		return object{"type": "integer"}
	case reflect.Int64:
		return object{"type": "integer", "format": "int64"}
	case reflect.Float64:
		return object{"type": "number", "format": "double"}
	case reflect.Slice:
		return object{"type": "array", "items": catalogSchema(value.Elem())}
	case reflect.Map:
		return object{"type": "object", "additionalProperties": catalogSchema(value.Elem())}
	case reflect.Struct:
		properties := object{}
		var required []string
		for field := range value.Fields() {
			tag := field.Tag.Get("json")
			if !field.IsExported() {
				continue
			}
			if field.Anonymous && tag == "" && field.Type.Kind() == reflect.Struct {
				embedded := catalogSchema(field.Type)
				for key, schema := range embedded["properties"].(object) {
					properties[key] = schema
				}
				embeddedRequired, _ := embedded["required"].([]string)
				required = append(required, embeddedRequired...)
				continue
			}
			name, options, _ := strings.Cut(tag, ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			properties[name] = catalogSchema(field.Type)
			if !strings.Contains(options, "omitempty") && !strings.Contains(options, "omitzero") {
				required = append(required, name)
			}
		}
		schema := object{"type": "object", "properties": properties}
		if len(required) > 0 {
			schema["required"] = required
		}
		return schema
	default:
		panic("unsupported public catalog field type: " + value.String())
	}
}
