# OpenAPI

Render interactive, read-only API references using Scalar. Specifications are validated during Markdown rendering and transferred directly to the isolated browser module. No project-specific JavaScript or external runtime CDN is required.

## Static sites

Add OpenAPI to the project's `.kumbukaplugins` after its first release:

```sh
kumbuka-cli plugins add --id me.kumbuka.openapi --repository kumbuka-me/plugins --plugin-version 0.1.0 --tag-prefix openapi/v --asset openapi
```

Reference the existing specification directly from a Markdown page:

````markdown
```openapi source="docs/openapi.yaml"

```
````

The CLI resolves the source relative to the site configuration directory. No OpenAPI-specific configuration or duplicate specification is required. Only use a trusted checkout intended for publishing.

## Wiki sources

In the wiki, upload a YAML or JSON attachment and choose **Insert as code block** in the attachment library, then select OpenAPI. The stored reference uses the existing attachment download path:

````markdown
```openapi source="/attachments/42/openapi.yaml"

```
````

To reuse a repository specification instead, enable External Files and configure a repository connection such as `echo`:

````markdown
```openapi source="repository:echo/docs/openapi.yaml"

```
````

External Files is only required for repository references. Inline and local or attachment sources do not depend on it.

## Inline specifications

````markdown
```openapi
openapi: 3.0.3
info:
  title: Example API
  version: 1.0.0
paths:
  /healthz:
    get:
      summary: Health check
      responses:
        "200":
          description: Healthy
```
````

JSON is supported too:

````markdown
```openapi
{"openapi":"3.1.0","info":{"title":"Example API","version":"1.0.0"},"paths":{}}
```
````

## Restrictions

OpenAPI 3.0.x and 3.1.x are accepted. Use JSON-compatible YAML, quote response-code keys and avoid YAML anchors and aliases. External references, external example values and JSON Schema base URI changes are rejected. Internal fragment references are retained for Scalar. Validation checks the basic structure, not every rule of the OpenAPI specification.

The plugin has no HTTP permission. Scalar receives the normalized specification directly, with request functionality, telemetry, credential persistence and Agent disabled. The existing browser sandbox remains in force. A plugin-local, in-memory storage adapter runs before Scalar initializes; preferences are discarded whenever the frame is recreated and never access browser-persistent storage. Do not include real secrets in a published specification.

The fallback contains the API title, version, description, operation summaries. The host provides a download of the specification text supplied to the renderer outside the sandbox. Theme changes remount the reference without reloading the page; expanded operation state is reset. The static overview remains available without JavaScript and during PDF export. The database-backed application accepts inline, attachment and configured repository sources; filesystem paths are only available in the CLI.

## Troubleshooting

If the build rejects a source path, check the path relative to the configuration and ensure the reference stays inside the project. If validation fails, check the specification's OpenAPI version, required metadata and internal references. If the browser module cannot initialize, the static fallback remains available.
