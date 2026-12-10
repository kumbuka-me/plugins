```openapi
openapi: 3.0.3
info:
  title: Example API
  version: 1.0.0
  description: Manage signals and inspect service health.
paths:
  /healthz:
    get:
      summary: Health check
      responses:
        "200":
          description: Healthy
  /signals:
    get:
      summary: List signals
      responses:
        "200":
          description: Signals
    post:
      summary: Create a signal
      responses:
        "201":
          description: Created
```
