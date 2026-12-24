# Deployment change

```diff title="deployment.yaml"
@@ -1,2 +1,3 @@
 spec:
-  replicas: 1
+  replicas: 3
+  minReadySeconds: 10
```

::: md-status {data-tone="caution"}
Review required
:::

??? note "Command output"
    ```text
    deployment.apps/example configured
    exit status 0
    ```
