# Request lifecycle

```mermaid
flowchart LR
    Client --> Gateway
    Gateway --> Service
    Service --> Worker
```

::: md-feature

:::: md-feature-icon
:lucide-server:
::::

:::: md-feature-body
### Worker

Handles the request.
::::

:::
